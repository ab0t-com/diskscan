// diskscan: a single-file, concurrent, security-aware disk usage scanner that
// emits a structured JSON report intended to be consumed by an agent (or human)
// to find waste, archive candidates, and forgotten data.
//
// Design goals:
//   - No assumptions: scan from any root, work as any user, degrade gracefully
//     on permission errors and unreadable filesystems.
//   - Security-aware: never follow symlinks, never read file contents, skip
//     pseudo-filesystems (/proc, /sys, /dev, ...), refuse to cross mount
//     boundaries unless asked, redact home paths optionally.
//   - Fast: bounded worker pool, depth-first walk per directory, single stat
//     per entry (using syscall.Stat_t for uid/gid/atime/ctime).
//   - Structured for agents: stable JSON schema, machine-readable categories,
//     ranked "interesting" lists (biggest dirs, biggest files, oldest files,
//     stalest data, categorized waste).
//
// Usage:  go run diskscan.go [-root /] [-out report.json] [flags...]
//
// Build:  go build -o diskscan diskscan.go
package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// execCommand is a tiny indirection so the probe layer below can stay free of
// the os/exec import in its function signatures. Combined output (stdout +
// stderr) is captured; we only inspect stdout but having stderr in the error
// is useful when the call fails (e.g. docker daemon not running).
func execCommand(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			return out, fmt.Errorf("%w: %s", err, strings.TrimSpace(string(ee.Stderr)))
		}
	}
	return out, err
}

// -----------------------------------------------------------------------------
// Schema
// -----------------------------------------------------------------------------

type Report struct {
	SchemaVersion string         `json:"schema_version"`
	GeneratedAt   time.Time      `json:"generated_at"`
	DurationMS    int64          `json:"duration_ms"`
	Host          string         `json:"host"`
	Roots         []string       `json:"roots"`
	Flags         map[string]any `json:"flags"`

	Volumes []Volume `json:"volumes"`

	Totals Totals `json:"totals"`

	// System surfaces not visible from a filesystem walk alone. All optional;
	// each subprobe degrades gracefully if its data source is unavailable.
	System SystemInfo `json:"system"`

	// Docker disk usage from `docker system df`. Absent if docker not in PATH
	// or the call failed (permission, daemon down, etc.).
	Docker *DockerInfo `json:"docker,omitempty"`

	// Hardlink savings: bytes the scanner would have double-counted if each
	// linked path were tallied separately. Lets the agent know "removing one
	// of N hardlinks won't reclaim its size".
	HardlinkSavingsBytes uint64 `json:"hardlink_savings_bytes"`

	// Coverage tells the agent (and the user) exactly what *wasn't* scanned
	// — permission-denied dirs, unscanned mounts, skipped pseudo-fs, perm
	// errors per path. Crucial because a non-root run silently drops huge
	// regions (/root, /var/lib/*, /opt/*) and the agent would otherwise
	// recommend cleanup based on an incomplete picture.
	Coverage Coverage `json:"coverage"`

	// Ranked lists — the primary signal for an agent looking for waste.
	TopDirectories  []DirEntry `json:"top_directories"`
	// Same as top_directories but suppresses "passthrough" parents whose size
	// is dominated by a single child. Recommends the narrowest dir that
	// actually explains the disk use — easier for an agent to act on.
	LeafDirectories []DirEntry `json:"leaf_directories"`
	TopFiles       []FileEntry `json:"top_files"`
	StaleFiles     []FileEntry `json:"stale_files"`        // big AND old by atime
	OldestFiles    []FileEntry `json:"oldest_files"`       // oldest mtime regardless of size
	RecentFiles    []FileEntry `json:"recently_modified"`  // very recent mtime, large
	WorldWritable  []FileEntry `json:"world_writable"`     // security surface
	SetuidFiles    []FileEntry `json:"setuid_setgid"`      // security surface
	BrokenSymlinks []string    `json:"broken_symlinks"`
	LargeSparse    []FileEntry `json:"large_sparse_files"` // alloc << logical

	// Categorized waste candidates. Each category is a list of directories that
	// matched the category's heuristic, sorted by size desc.
	Categories map[string][]DirEntry `json:"categories"`

	// Per-owner rollup — who is using the disk.
	Owners []OwnerStat `json:"owners"`

	// Per-extension rollup — what kind of data dominates.
	Extensions []ExtensionStat `json:"extensions"`

	// Errors encountered (permission denied, stat failures, etc.). Capped.
	Errors []ScanError `json:"errors"`

	// Counts only (not full content) — useful sanity check.
	Counters Counters `json:"counters"`
}

type Volume struct {
	Mountpoint string  `json:"mountpoint"`
	Device     string  `json:"device"`
	FSType     string  `json:"fstype"`
	TotalBytes uint64  `json:"total_bytes"`
	FreeBytes  uint64  `json:"free_bytes"`
	UsedBytes  uint64  `json:"used_bytes"`
	UsedPct    float64 `json:"used_pct"`
	Inodes     uint64  `json:"inodes_total"`
	InodesFree uint64  `json:"inodes_free"`
	ReadOnly   bool    `json:"read_only"`
}

type Totals struct {
	LogicalBytes   uint64 `json:"logical_bytes"`   // sum of file sizes
	AllocatedBytes uint64 `json:"allocated_bytes"` // sum of 512*blocks
	FileCount      uint64 `json:"file_count"`
	DirCount       uint64 `json:"dir_count"`
	SymlinkCount   uint64 `json:"symlink_count"`
	OtherCount     uint64 `json:"other_count"`
}

type Counters struct {
	WalkedDirs       uint64 `json:"walked_dirs"`
	SkippedDirs      uint64 `json:"skipped_dirs"`
	PermissionErrors uint64 `json:"permission_errors"`
	OtherErrors      uint64 `json:"other_errors"`
}

type DirEntry struct {
	Path           string `json:"path"`
	// Subtree totals (this dir + all descendants).
	LogicalBytes   uint64 `json:"logical_bytes"`
	AllocatedBytes uint64 `json:"allocated_bytes"`
	FileCount      uint64 `json:"file_count"`
	DirCount       uint64 `json:"dir_count"`
	// "Own" = files directly in this dir, NOT counting descendants. Lets an
	// agent tell "this dir is heavy because of one big child" vs "this dir
	// itself holds many big files".
	OwnLogicalBytes   uint64 `json:"own_logical_bytes"`
	OwnAllocatedBytes uint64 `json:"own_allocated_bytes"`
	OwnFileCount      uint64 `json:"own_file_count"`
	// Largest immediate child dir, by allocated bytes. Helps the agent
	// navigate down the tree without re-reading the whole report.
	LargestChildPath  string `json:"largest_child_path,omitempty"`
	LargestChildBytes uint64 `json:"largest_child_bytes,omitempty"`

	Depth     int       `json:"depth"`
	OwnerUID  uint32    `json:"owner_uid"`
	OwnerName string    `json:"owner_name"`
	GroupGID  uint32    `json:"group_gid"`
	GroupName string    `json:"group_name"`
	Mode      string    `json:"mode"`
	MTime     time.Time `json:"mtime"`
	// NewestMTime/OldestMTime/NewestATime describe the subtree, useful to spot
	// "nothing here has been touched in 2 years" directories.
	NewestMTime time.Time `json:"newest_mtime,omitempty"`
	OldestMTime time.Time `json:"oldest_mtime,omitempty"`
	NewestATime time.Time `json:"newest_atime,omitempty"`
	Categories  []string  `json:"categories,omitempty"`
}

type FileEntry struct {
	Path           string    `json:"path"`
	LogicalBytes   uint64    `json:"logical_bytes"`
	AllocatedBytes uint64    `json:"allocated_bytes"`
	OwnerUID       uint32    `json:"owner_uid"`
	OwnerName      string    `json:"owner_name"`
	GroupGID       uint32    `json:"group_gid"`
	GroupName      string    `json:"group_name"`
	Mode           string    `json:"mode"`
	MTime          time.Time `json:"mtime"`
	ATime          time.Time `json:"atime"`
	CTime          time.Time `json:"ctime"`
	AgeDays        int       `json:"age_days"`
	UnusedDays     int       `json:"unused_days"`
	Ext            string    `json:"ext,omitempty"`
	Category       string    `json:"category,omitempty"`
	// HardlinkCount = st.Nlink. When >1 the file shares blocks with other
	// paths; HardlinkDedup is true on every occurrence *except* the first
	// scanned, so the agent can avoid double-counting and can recognise that
	// "deleting" one path will not actually free disk until the last link is
	// removed.
	HardlinkCount uint32 `json:"hardlink_count,omitempty"`
	HardlinkDedup bool   `json:"hardlink_dedup,omitempty"`
}

type OwnerStat struct {
	UID          uint32 `json:"uid"`
	Name         string `json:"name"`
	LogicalBytes uint64 `json:"logical_bytes"`
	FileCount    uint64 `json:"file_count"`
}

type ExtensionStat struct {
	Ext          string `json:"ext"`
	LogicalBytes uint64 `json:"logical_bytes"`
	FileCount    uint64 `json:"file_count"`
}

type ScanError struct {
	Path string `json:"path"`
	Err  string `json:"err"`
	Kind string `json:"kind"` // "permission" | "stat" | "readdir" | "other"
}

// Coverage is the "what's missing" summary. We genuinely cannot know the
// size of permission-denied directories without reading them, so the agent
// must treat them as a known unknown — the field IsLikelyIncomplete is set
// when any of these conditions hold, prompting the agent to recommend a
// sudo re-scan or `-cross-device` re-scan before acting on findings.
type Coverage struct {
	WalkedBytes          uint64   `json:"walked_bytes"`           // total scanned (= totals.allocated_bytes)
	PermissionDeniedDirs []string `json:"permission_denied_dirs"` // dirs we couldn't readdir
	PermissionDeniedCount int     `json:"permission_denied_count"`
	UnscannedMountBytes  uint64   `json:"unscanned_mount_bytes"`  // sum of used_bytes for mounts we didn't cross
	UnscannedMountCount  int      `json:"unscanned_mount_count"`
	SkippedPseudoFSCount int      `json:"skipped_pseudo_fs_count"` // /proc /sys /dev /snap etc.
	RanAsUID             uint32   `json:"ran_as_uid"`
	RanAsRoot            bool     `json:"ran_as_root"`
	IsLikelyIncomplete   bool     `json:"is_likely_incomplete"`   // true if any of the above suggest gaps
	Recommendation       string   `json:"recommendation,omitempty"`
}

// SystemInfo bundles non-filesystem-walk signals: swap, kernels, journals,
// apt cache, snap packages, unscanned mounts, raw block devices. Every field
// is populated by an independent probe that fails silently if the source is
// not available (no permission, file missing, command absent). The
// corresponding ProbeErrors entry records what went wrong.
type SystemInfo struct {
	KernelRelease         string        `json:"kernel_release,omitempty"`
	SwapFiles             []SwapEntry   `json:"swap_files,omitempty"`
	BootKernels           []KernelEntry `json:"boot_kernels,omitempty"`
	// Numeric bytes fields are NOT omitempty: 0 is a meaningful "probed and
	// found nothing" signal, distinct from absence-of-probe. Serialising 0
	// also stops downstream agents tripping on null arithmetic.
	KernelModulesBytes    uint64        `json:"kernel_modules_bytes"`
	JournalDiskUsageBytes uint64        `json:"journal_disk_usage_bytes"`
	AptArchivesBytes      uint64        `json:"apt_archives_bytes"`
	AptListsBytes         uint64        `json:"apt_lists_bytes"`
	SnapPackages          []SnapPackage `json:"snap_packages,omitempty"`
	SnapMountsBytes       uint64        `json:"snap_mounts_bytes"`
	UnscannedMounts       []Volume      `json:"unscanned_mounts,omitempty"`
	BlockDevices          []BlockDevice `json:"block_devices,omitempty"`
	CoredumpsBytes        uint64        `json:"coredumps_bytes"`
	CrashReportsBytes     uint64        `json:"crash_reports_bytes"`
	ProbeErrors           []ScanError   `json:"probe_errors,omitempty"`
}

type SwapEntry struct {
	Path     string `json:"path"`
	Type     string `json:"type"`     // file | partition
	SizeKB   uint64 `json:"size_kb"`
	UsedKB   uint64 `json:"used_kb"`
	Priority int    `json:"priority"`
}

type KernelEntry struct {
	Path      string    `json:"path"`
	Version   string    `json:"version"`
	SizeBytes uint64    `json:"size_bytes"`
	MTime     time.Time `json:"mtime"`
	InUse     bool      `json:"in_use"` // matches uname -r
}

type SnapPackage struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Revision  string `json:"revision"`
	Tracking  string `json:"tracking,omitempty"`
	Publisher string `json:"publisher,omitempty"`
}

type BlockDevice struct {
	Major  int    `json:"major"`
	Minor  int    `json:"minor"`
	Name   string `json:"name"`
	SizeKB uint64 `json:"size_kb"`
}

// DockerInfo mirrors `docker system df --format json` with reclaimable bytes
// promoted to a top-level total. Active counts are kept so the agent can tell
// if a "reclaimable" image is actually in use by a running container.
type DockerInfo struct {
	Available             bool          `json:"available"`
	Error                 string        `json:"error,omitempty"`
	Images                DockerDF      `json:"images"`
	Containers            DockerDF      `json:"containers"`
	LocalVolumes          DockerDF      `json:"local_volumes"`
	BuildCache            DockerDF      `json:"build_cache"`
	TotalSizeBytes        uint64        `json:"total_size_bytes"`
	TotalReclaimableBytes uint64        `json:"total_reclaimable_bytes"`

	// Deep detail from `docker system df -v`, sorted largest-first. Empty if the
	// verbose probe failed (the summary buckets above still populate).
	ImageDetail      []DockerImage           `json:"image_detail,omitempty"`
	ContainerDetail  []DockerContainer       `json:"container_detail,omitempty"`
	VolumeDetail     []DockerVolume          `json:"volume_detail,omitempty"`
	BuildCacheDetail []DockerBuildCacheEntry `json:"build_cache_detail,omitempty"`

	// Pre-computed safe-prune hints so an agent doesn't have to re-derive them.
	// Each *Bytes is the disk that prune of that class would reclaim.
	DanglingImages       int    `json:"dangling_images"`        // untagged; `docker image prune`
	UnusedImages         int    `json:"unused_images"`          // tagged but no container; `docker image prune -a`
	UnusedImageBytes     uint64 `json:"unused_image_bytes"`     // unique bytes of dangling+unused images
	StoppedContainers    int    `json:"stopped_containers"`     // `docker container prune`
	StoppedContainerBytes uint64 `json:"stopped_container_bytes"` // writable layers of non-running containers
	UnusedVolumes        int    `json:"unused_volumes"`         // Links==0; `docker volume prune` (REVIEW: may hold data)
	UnusedVolumeBytes    uint64 `json:"unused_volume_bytes"`
	IdleBuildCacheBytes  uint64 `json:"idle_build_cache_bytes"` // not-in-use cache; `docker builder prune`
}

type DockerDF struct {
	Total            int    `json:"total"`
	Active           int    `json:"active"`
	SizeBytes        uint64 `json:"size_bytes"`
	ReclaimableBytes uint64 `json:"reclaimable_bytes"`
}

// Deep per-object Docker detail, parsed from `docker system df -v`. The summary
// DockerDF buckets above answer "how much is reclaimable"; these answer "which
// objects, and is each safe to remove". Byte fields are parsed from Docker's
// human-readable sizes (approximate, same base-1024 convention as the summary).
type DockerImage struct {
	ID           string `json:"id"`
	Repository   string `json:"repository"`
	Tag          string `json:"tag"`
	CreatedSince string `json:"created_since,omitempty"`
	SizeBytes    uint64 `json:"size_bytes"`
	SharedBytes  uint64 `json:"shared_bytes"`  // layers shared with other images
	UniqueBytes  uint64 `json:"unique_bytes"`  // freed if THIS image is removed
	Containers   int    `json:"containers"`    // containers using it; 0 = unused
	Dangling     bool   `json:"dangling"`      // untagged <none> layer
}

type DockerContainer struct {
	ID           string `json:"id"`
	Names        string `json:"names"`
	Image        string `json:"image"`
	State        string `json:"state"`            // running | exited | created | paused | dead
	Status       string `json:"status,omitempty"`
	RWBytes      uint64 `json:"rw_bytes"`         // writable layer; freed on `docker rm`
	VirtualBytes uint64 `json:"virtual_bytes"`    // rw layer + image
	LocalVolumes int    `json:"local_volumes"`
	CreatedSince string `json:"created_since,omitempty"`
}

type DockerVolume struct {
	Name       string `json:"name"`
	Driver     string `json:"driver,omitempty"`
	Mountpoint string `json:"mountpoint,omitempty"`
	Links      int    `json:"links"`      // containers referencing it; 0 = unused
	SizeBytes  uint64 `json:"size_bytes"`
}

type DockerBuildCacheEntry struct {
	ID            string `json:"id"`
	CacheType     string `json:"cache_type,omitempty"`
	SizeBytes     uint64 `json:"size_bytes"`
	InUse         bool   `json:"in_use"`
	Shared        bool   `json:"shared"`
	UsageCount    int    `json:"usage_count"`
	LastUsedSince string `json:"last_used_since,omitempty"`
}

// -----------------------------------------------------------------------------
// Config
// -----------------------------------------------------------------------------

type Config struct {
	Roots         []string
	OutPath       string
	TopN          int
	StaleDays     int
	RecentDays    int
	MinReportSize uint64
	Workers       int
	CrossDevice   bool
	IncludePseudo bool
	FollowSymlink bool
	RedactHome    bool
	MaxErrors     int
	Quiet         bool
	AllowExternal bool          // run docker/snap CLIs to enrich the report
	ProbeTimeout  time.Duration // hard cap per external command
}

// Pseudo-filesystem mountpoints (Linux). We skip these by default.
var defaultSkipPaths = map[string]bool{
	"/proc":            true,
	"/sys":             true,
	"/dev":             true,
	"/run":             true,
	"/var/run":         true,
	"/var/lock":        true,
	"/snap":            true, // squashfs mounts, double-counting
	"/sys/fs/cgroup":   true,
	"/run/user":        true,
	"/run/lock":        true,
	"/proc/sys/fs/binfmt_misc": true,
}

var pseudoFSTypes = map[string]bool{
	"proc": true, "sysfs": true, "devpts": true, "devtmpfs": true,
	"cgroup": true, "cgroup2": true, "pstore": true, "bpf": true,
	"tracefs": true, "debugfs": true, "securityfs": true, "fuse.gvfsd-fuse": true,
	"autofs": true, "mqueue": true, "hugetlbfs": true, "fusectl": true,
	"configfs": true, "binfmt_misc": true, "rpc_pipefs": true, "nsfs": true,
	"squashfs": true,
}

// Category heuristics: dir name -> category. The walker tags a dir when its
// basename matches; the report rolls up matched subtrees per category.
var dirCategories = map[string]string{
	"node_modules":     "build_artifact_node",
	".venv":            "build_artifact_python",
	"venv":             "build_artifact_python",
	"__pycache__":      "build_artifact_python",
	".tox":             "build_artifact_python",
	".mypy_cache":      "build_artifact_python",
	".pytest_cache":    "build_artifact_python",
	".ruff_cache":      "build_artifact_python",
	"target":           "build_artifact_rust_or_java",
	"build":            "build_artifact_generic",
	"dist":             "build_artifact_generic",
	"out":              "build_artifact_generic",
	".next":            "build_artifact_next",
	".nuxt":            "build_artifact_nuxt",
	".gradle":          "build_cache_gradle",
	".m2":              "build_cache_maven",
	".cargo":           "build_cache_cargo",
	"vendor":           "vendored_deps",
	".cache":           "cache_generic",
	"Cache":            "cache_generic",
	"tmp":              "tmp_dir",
	"temp":             "tmp_dir",
	".Trash":           "trash",
	".Trash-1000":      "trash",
	"Trash":            "trash",
	".git":             "vcs_git",
	".hg":              "vcs_hg",
	".svn":             "vcs_svn",
	"logs":             "logs",
	"log":              "logs",
	"crash":            "crash_reports",
	// Intentionally NOT mapping "core" / "coredump" / "caches" — too many
	// false positives from legitimate package subdirs with those names.
	"backups":          "backups",
	"backup":           "backups",
	".docker":          "docker_state",
	"docker":           "docker_state",
	"containerd":       "container_state",
}

// File extension categories.
var extCategoryMap = map[string]string{
	".log":   "log",
	".gz":    "archive",
	".tgz":   "archive",
	".tar":   "archive",
	".zip":   "archive",
	".bz2":   "archive",
	".xz":    "archive",
	".7z":    "archive",
	".iso":   "disk_image",
	".img":   "disk_image",
	".vmdk":  "vm_image",
	".qcow2": "vm_image",
	".vdi":   "vm_image",
	".dmp":   "core_dump",
	".core":  "core_dump",
	".mp4":   "media",
	".mov":   "media",
	".mkv":   "media",
	".avi":   "media",
	".webm":  "media",
	".pcap":  "capture",
	".dump":  "db_dump",
	".sql":   "db_dump",
}

// Path-substring categories (matched against absolute path).
var pathSubstringCategories = []struct {
	needle string
	cat    string
}{
	{"/.cache/", "cache_generic"},
	{"/.npm/", "cache_npm"},
	{"/.cache/pip/", "cache_pip"},
	{"/.cache/yarn/", "cache_yarn"},
	{"/.cache/go-build/", "cache_go_build"},
	{"/go/pkg/", "cache_go_mod"},
	{"/var/cache/", "cache_system"},
	{"/var/lib/docker/", "docker_state"},
	{"/var/lib/containerd/", "container_state"},
	{"/var/log/", "logs"},
	{"/var/tmp/", "tmp_dir"},
	{"/var/crash/", "crash_reports"},
	{"/.local/share/Trash/", "trash"},
}

// -----------------------------------------------------------------------------
// Scanner
// -----------------------------------------------------------------------------

type scanner struct {
	cfg Config

	mu         sync.Mutex
	allDirs    []*DirEntry // every directory we walked
	allFiles   []*FileEntry
	owners     map[uint32]*OwnerStat
	extStats   map[string]*ExtensionStat
	errs       []ScanError
	counters   Counters
	totals     Totals
	rootDevs   map[uint64]bool // device IDs of roots, for cross-device check
	userCache  sync.Map        // uid -> name
	groupCache sync.Map        // gid -> name
	broken     []string
	worldW     []*FileEntry
	suidSGID   []*FileEntry
	sparse     []*FileEntry
	// Hardlink dedup: (dev,inode) -> first-seen-path. A file with nlink>1
	// occupies one inode but appears under N paths; we count bytes once.
	seenInodes      sync.Map
	hardlinkSavings uint64 // bytes that would have been double-counted
}

var bigSparseRatio = 4 // logical >= 4x allocated AND >= 16MB

func newScanner(cfg Config) *scanner {
	return &scanner{
		cfg:      cfg,
		owners:   make(map[uint32]*OwnerStat),
		extStats: make(map[string]*ExtensionStat),
		rootDevs: make(map[uint64]bool),
	}
}

func (s *scanner) recordErr(path string, err error, kind string) {
	if errors.Is(err, fs.ErrPermission) || strings.Contains(err.Error(), "permission denied") {
		kind = "permission"
		atomic.AddUint64(&s.counters.PermissionErrors, 1)
	} else {
		atomic.AddUint64(&s.counters.OtherErrors, 1)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.errs) < s.cfg.MaxErrors {
		s.errs = append(s.errs, ScanError{Path: path, Err: err.Error(), Kind: kind})
	}
}

func (s *scanner) lookupUser(uid uint32) string {
	if v, ok := s.userCache.Load(uid); ok {
		return v.(string)
	}
	name := strconv.FormatUint(uint64(uid), 10)
	if u, err := user.LookupId(name); err == nil {
		name = u.Username
	}
	s.userCache.Store(uid, name)
	return name
}

func (s *scanner) lookupGroup(gid uint32) string {
	if v, ok := s.groupCache.Load(gid); ok {
		return v.(string)
	}
	name := strconv.FormatUint(uint64(gid), 10)
	if g, err := user.LookupGroupId(name); err == nil {
		name = g.Name
	}
	s.groupCache.Store(gid, name)
	return name
}

// walk uses a fixed-size worker pool consuming from a work queue. This avoids
// the deadlock you'd get from "spawn-a-goroutine-per-child" + bounded
// semaphore — parents waiting on the semaphore to spawn children while all
// slots are held by other parents in the same wait state. Here, workers pop
// directories from a channel, scan them, push child dirs back onto the
// channel, and exit when an atomic "in-flight" counter hits zero.
func (s *scanner) walk(root string) {
	// Resolve root, stat it, record its device.
	rootInfo, err := os.Lstat(root)
	if err != nil {
		s.recordErr(root, err, "stat")
		return
	}
	if !rootInfo.IsDir() {
		s.recordErr(root, errors.New("root is not a directory"), "other")
		return
	}
	if st, ok := rootInfo.Sys().(*syscall.Stat_t); ok {
		s.mu.Lock()
		s.rootDevs[uint64(st.Dev)] = true
		s.mu.Unlock()
	}

	type job struct {
		path  string
		depth int
	}
	// Buffered generously so workers rarely block on push. If the buffer ever
	// does fill (huge fan-out dirs), we fall back to scanning inline.
	queue := make(chan job, 1<<16)
	var inFlight int64 = 1
	queue <- job{path: root, depth: 0}

	var scanOne func(path string, depth int)
	scanOne = func(path string, depth int) {
		atomic.AddUint64(&s.counters.WalkedDirs, 1)

		// Stat the dir itself.
		dInfo, err := os.Lstat(path)
		if err != nil {
			s.recordErr(path, err, "stat")
			return
		}
		dStat, _ := dInfo.Sys().(*syscall.Stat_t)
		dirEntry := &DirEntry{
			Path:  path,
			Depth: depth,
			Mode:  dInfo.Mode().String(),
		}
		if dStat != nil {
			dirEntry.OwnerUID = dStat.Uid
			dirEntry.OwnerName = s.lookupUser(dStat.Uid)
			dirEntry.GroupGID = dStat.Gid
			dirEntry.GroupName = s.lookupGroup(dStat.Gid)
			dirEntry.MTime = time.Unix(dStat.Mtim.Sec, dStat.Mtim.Nsec)
		}

		// Tag dir-name category.
		base := filepath.Base(path)
		if cat, ok := dirCategories[base]; ok {
			dirEntry.Categories = append(dirEntry.Categories, cat)
		}
		// Tag path-substring categories.
		for _, p := range pathSubstringCategories {
			if strings.Contains(path+"/", p.needle) {
				dirEntry.Categories = appendUnique(dirEntry.Categories, p.cat)
			}
		}

		entries, err := os.ReadDir(path)
		if err != nil {
			s.recordErr(path, err, "readdir")
			s.mu.Lock()
			s.allDirs = append(s.allDirs, dirEntry)
			s.mu.Unlock()
			return
		}

		var localLogical, localAlloc uint64
		var localFiles, localDirs uint64
		var newestM, oldestM, newestA time.Time

		for _, e := range entries {
			full := filepath.Join(path, e.Name())
			info, err := e.Info()
			if err != nil {
				s.recordErr(full, err, "stat")
				continue
			}
			st, _ := info.Sys().(*syscall.Stat_t)
			mode := info.Mode()

			switch {
			case mode&os.ModeSymlink != 0:
				atomic.AddUint64(&s.totals.SymlinkCount, 1)
				// Detect broken symlinks (best-effort, cheap).
				if _, err := os.Stat(full); err != nil {
					s.mu.Lock()
					if len(s.broken) < s.cfg.TopN*2 {
						s.broken = append(s.broken, full)
					}
					s.mu.Unlock()
				}
				continue

			case mode.IsDir():
				if s.shouldSkipDir(full, st) {
					atomic.AddUint64(&s.counters.SkippedDirs, 1)
					continue
				}
				localDirs++
				atomic.AddUint64(&s.totals.DirCount, 1)
				atomic.AddInt64(&inFlight, 1)
				// Non-blocking push; if buffer is somehow full, scan inline
				// to avoid deadlock on pathological fan-out.
				select {
				case queue <- job{path: full, depth: depth + 1}:
				default:
					scanOne(full, depth+1)
					atomic.AddInt64(&inFlight, -1)
				}

			case mode.IsRegular():
				localFiles++
				atomic.AddUint64(&s.totals.FileCount, 1)
				logical := uint64(info.Size())
				var alloc uint64
				if st != nil {
					alloc = uint64(st.Blocks) * 512
				}
				// Hardlink dedup. A file with nlink>1 shares its blocks with
				// other paths; we count bytes once globally so size totals
				// reflect actual disk pressure, not path count. The per-dir
				// rollup still counts the path so directory file_count is
				// accurate.
				dedup := false
				if st != nil && st.Nlink > 1 {
					key := uint64(st.Dev)<<32 ^ uint64(st.Ino)
					if _, loaded := s.seenInodes.LoadOrStore(key, full); loaded {
						dedup = true
						atomic.AddUint64(&s.hardlinkSavings, alloc)
					}
				}
				if !dedup {
					localLogical += logical
					localAlloc += alloc
					atomic.AddUint64(&s.totals.LogicalBytes, logical)
					atomic.AddUint64(&s.totals.AllocatedBytes, alloc)
				}

				fe := s.fileEntry(full, info, st)
				fe.HardlinkCount = 0
				if st != nil {
					fe.HardlinkCount = uint32(st.Nlink)
				}
				fe.HardlinkDedup = dedup
				// Update subtree min/max times from this file.
				if newestM.IsZero() || fe.MTime.After(newestM) {
					newestM = fe.MTime
				}
				if oldestM.IsZero() || fe.MTime.Before(oldestM) {
					oldestM = fe.MTime
				}
				if newestA.IsZero() || fe.ATime.After(newestA) {
					newestA = fe.ATime
				}
				s.recordFile(fe)

			default:
				atomic.AddUint64(&s.totals.OtherCount, 1)
			}
		}

		dirEntry.LogicalBytes = localLogical
		dirEntry.AllocatedBytes = localAlloc
		dirEntry.FileCount = localFiles
		dirEntry.DirCount = localDirs
		dirEntry.OwnLogicalBytes = localLogical
		dirEntry.OwnAllocatedBytes = localAlloc
		dirEntry.OwnFileCount = localFiles
		dirEntry.NewestMTime = newestM
		dirEntry.OldestMTime = oldestM
		dirEntry.NewestATime = newestA

		s.mu.Lock()
		s.allDirs = append(s.allDirs, dirEntry)
		s.mu.Unlock()
	}

	var wg sync.WaitGroup
	workers := s.cfg.Workers
	if workers < 1 {
		workers = 1
	}
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range queue {
				scanOne(j.path, j.depth)
				if atomic.AddInt64(&inFlight, -1) == 0 {
					close(queue)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func (s *scanner) shouldSkipDir(path string, st *syscall.Stat_t) bool {
	if !s.cfg.IncludePseudo {
		if defaultSkipPaths[path] {
			return true
		}
		// Also skip any subdir under /proc, /sys, /dev explicitly.
		for skip := range defaultSkipPaths {
			if strings.HasPrefix(path, skip+"/") {
				return true
			}
		}
	}
	if !s.cfg.CrossDevice && st != nil {
		s.mu.Lock()
		known := s.rootDevs[uint64(st.Dev)]
		s.mu.Unlock()
		if !known {
			return true
		}
	}
	return false
}

func (s *scanner) fileEntry(path string, info fs.FileInfo, st *syscall.Stat_t) *FileEntry {
	fe := &FileEntry{
		Path:         path,
		LogicalBytes: uint64(info.Size()),
		Mode:         info.Mode().String(),
		MTime:        info.ModTime(),
		Ext:          strings.ToLower(filepath.Ext(path)),
	}
	if st != nil {
		fe.OwnerUID = st.Uid
		fe.OwnerName = s.lookupUser(st.Uid)
		fe.GroupGID = st.Gid
		fe.GroupName = s.lookupGroup(st.Gid)
		fe.AllocatedBytes = uint64(st.Blocks) * 512
		fe.ATime = time.Unix(st.Atim.Sec, st.Atim.Nsec)
		fe.CTime = time.Unix(st.Ctim.Sec, st.Ctim.Nsec)
	}
	now := time.Now()
	fe.AgeDays = int(now.Sub(fe.MTime).Hours() / 24)
	if !fe.ATime.IsZero() {
		fe.UnusedDays = int(now.Sub(fe.ATime).Hours() / 24)
	}
	if cat, ok := extCategoryMap[fe.Ext]; ok {
		fe.Category = cat
	}
	return fe
}

func (s *scanner) recordFile(fe *FileEntry) {
	s.mu.Lock()
	s.allFiles = append(s.allFiles, fe)
	// Owner rollup
	if o, ok := s.owners[fe.OwnerUID]; ok {
		o.LogicalBytes += fe.LogicalBytes
		o.FileCount++
	} else {
		s.owners[fe.OwnerUID] = &OwnerStat{
			UID: fe.OwnerUID, Name: fe.OwnerName,
			LogicalBytes: fe.LogicalBytes, FileCount: 1,
		}
	}
	// Extension rollup
	ext := fe.Ext
	if ext == "" {
		ext = "(none)"
	}
	if e, ok := s.extStats[ext]; ok {
		e.LogicalBytes += fe.LogicalBytes
		e.FileCount++
	} else {
		s.extStats[ext] = &ExtensionStat{
			Ext: ext, LogicalBytes: fe.LogicalBytes, FileCount: 1,
		}
	}
	// Security buckets
	if fe.LogicalBytes > 0 {
		// world-writable regular file
		if modeStr := fe.Mode; len(modeStr) >= 10 && modeStr[8] == 'w' {
			if len(s.worldW) < s.cfg.TopN {
				s.worldW = append(s.worldW, fe)
			}
		}
	}
	// setuid/setgid
	if strings.ContainsAny(fe.Mode, "us") || strings.Contains(fe.Mode, "S") {
		// Mode flags: u (setuid), s/S (setgid), t (sticky). Be permissive.
		if len(s.suidSGID) < s.cfg.TopN {
			s.suidSGID = append(s.suidSGID, fe)
		}
	}
	// sparse-ish
	if fe.LogicalBytes >= 16<<20 && fe.AllocatedBytes > 0 &&
		fe.LogicalBytes/fe.AllocatedBytes >= uint64(bigSparseRatio) {
		if len(s.sparse) < s.cfg.TopN {
			s.sparse = append(s.sparse, fe)
		}
	}
	s.mu.Unlock()
}

// -----------------------------------------------------------------------------
// System probes — populate SystemInfo and Docker. Each probe is a small,
// independent function. They all fail silently and append to probeErrors so
// the agent can tell what was attempted vs what succeeded.
// -----------------------------------------------------------------------------

type probeCtx struct {
	allowExternal bool
	timeout       time.Duration
	mu            sync.Mutex
	errs          []ScanError
}

func (p *probeCtx) note(kind, path string, err error) {
	if err == nil {
		return
	}
	p.mu.Lock()
	p.errs = append(p.errs, ScanError{Path: path, Err: err.Error(), Kind: kind})
	p.mu.Unlock()
}

// runCmd runs a command with a hard timeout. Returns stdout bytes. Used for
// docker/snap probes — anything that might block or wait on a daemon.
func runCmd(name string, args []string, timeout time.Duration) ([]byte, error) {
	type res struct {
		out []byte
		err error
	}
	ch := make(chan res, 1)
	go func() {
		// We use os/exec via a thin wrapper so the import stays at the top.
		out, err := execCommand(name, args...)
		ch <- res{out, err}
	}()
	select {
	case r := <-ch:
		return r.out, r.err
	case <-time.After(timeout):
		return nil, fmt.Errorf("timeout after %s", timeout)
	}
}

func probeKernel(p *probeCtx) string {
	data, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		p.note("probe.kernel", "/proc/sys/kernel/osrelease", err)
		return ""
	}
	return strings.TrimSpace(string(data))
}

func probeSwap(p *probeCtx) []SwapEntry {
	data, err := os.ReadFile("/proc/swaps")
	if err != nil {
		p.note("probe.swap", "/proc/swaps", err)
		return nil
	}
	lines := strings.Split(string(data), "\n")
	var out []SwapEntry
	for i, line := range lines {
		if i == 0 || line == "" {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 5 {
			continue
		}
		size, _ := strconv.ParseUint(f[2], 10, 64)
		used, _ := strconv.ParseUint(f[3], 10, 64)
		pri, _ := strconv.Atoi(f[4])
		out = append(out, SwapEntry{
			Path: f[0], Type: f[1], SizeKB: size, UsedKB: used, Priority: pri,
		})
	}
	return out
}

func probeKernels(p *probeCtx, running string) []KernelEntry {
	matches, err := filepath.Glob("/boot/vmlinuz-*")
	if err != nil {
		p.note("probe.kernels", "/boot/vmlinuz-*", err)
		return nil
	}
	var out []KernelEntry
	for _, m := range matches {
		info, err := os.Lstat(m)
		if err != nil {
			continue
		}
		ver := strings.TrimPrefix(filepath.Base(m), "vmlinuz-")
		out = append(out, KernelEntry{
			Path: m, Version: ver, SizeBytes: uint64(info.Size()),
			MTime: info.ModTime(), InUse: ver == running,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].MTime.After(out[j].MTime) })
	return out
}

// probeDirSize sums regular file sizes under root, best effort, NOT recursive
// into other filesystems. Used for journal/apt/coredump quick probes where a
// full walk is overkill. Errors silently — the agent sees 0 if it failed.
func probeDirSize(root string) uint64 {
	var total uint64
	rootDev := uint64(0)
	if st, err := os.Lstat(root); err == nil {
		if sst, ok := st.Sys().(*syscall.Stat_t); ok {
			rootDev = uint64(sst.Dev)
		}
	}
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if info, err := d.Info(); err == nil {
				if sst, ok := info.Sys().(*syscall.Stat_t); ok && rootDev != 0 && uint64(sst.Dev) != rootDev {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += uint64(info.Size())
		}
		return nil
	})
	return total
}

func probeSnap(p *probeCtx) []SnapPackage {
	if !p.allowExternal {
		return nil
	}
	if _, err := exec.LookPath("snap"); err != nil {
		return nil
	}
	out, err := runCmd("snap", []string{"list"}, p.timeout)
	if err != nil {
		p.note("probe.snap", "snap list", err)
		return nil
	}
	lines := strings.Split(string(out), "\n")
	var pkgs []SnapPackage
	for i, line := range lines {
		if i == 0 || line == "" {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		pkg := SnapPackage{Name: f[0], Version: f[1], Revision: f[2]}
		if len(f) >= 4 {
			pkg.Tracking = f[3]
		}
		if len(f) >= 5 {
			pkg.Publisher = f[4]
		}
		pkgs = append(pkgs, pkg)
	}
	return pkgs
}

func probeBlockDevices(p *probeCtx) []BlockDevice {
	data, err := os.ReadFile("/proc/partitions")
	if err != nil {
		p.note("probe.blockdev", "/proc/partitions", err)
		return nil
	}
	var out []BlockDevice
	for i, line := range strings.Split(string(data), "\n") {
		if i < 2 || line == "" {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		maj, _ := strconv.Atoi(f[0])
		min, _ := strconv.Atoi(f[1])
		size, _ := strconv.ParseUint(f[2], 10, 64)
		out = append(out, BlockDevice{Major: maj, Minor: min, SizeKB: size, Name: f[3]})
	}
	return out
}

// probeUnscannedMounts returns volumes from readVolumes() that we did NOT
// traverse (different device from any scan root). Lets the agent know "there
// is a 500GB NFS mount you didn't scan; here's its used%".
func probeUnscannedMounts(volumes []Volume, scannedDevs map[uint64]bool) []Volume {
	var out []Volume
	for _, v := range volumes {
		var st syscall.Stat_t
		if syscall.Stat(v.Mountpoint, &st) != nil {
			continue
		}
		if !scannedDevs[uint64(st.Dev)] {
			out = append(out, v)
		}
	}
	return out
}

func probeDocker(p *probeCtx) *DockerInfo {
	if !p.allowExternal {
		return nil
	}
	if _, err := exec.LookPath("docker"); err != nil {
		return nil
	}
	out, err := runCmd("docker", []string{"system", "df", "--format", "{{json .}}"}, p.timeout)
	if err != nil {
		return &DockerInfo{Available: false, Error: err.Error()}
	}
	info := &DockerInfo{Available: true}
	// Each line is a JSON object: {Type, TotalCount, Active, Size, Reclaimable}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var row struct {
			Type        string `json:"Type"`
			TotalCount  string `json:"TotalCount"`
			Active      string `json:"Active"`
			Size        string `json:"Size"`
			Reclaimable string `json:"Reclaimable"`
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			continue
		}
		total, _ := strconv.Atoi(row.TotalCount)
		active, _ := strconv.Atoi(row.Active)
		// Size is human-readable like "944.9MB". Reclaimable like "365.9MB (38%)".
		size := parseDockerSize(row.Size)
		reclaim := parseDockerSize(row.Reclaimable)
		entry := DockerDF{Total: total, Active: active, SizeBytes: size, ReclaimableBytes: reclaim}
		switch row.Type {
		case "Images":
			info.Images = entry
		case "Containers":
			info.Containers = entry
		case "Local Volumes":
			info.LocalVolumes = entry
		case "Build Cache":
			info.BuildCache = entry
		}
		info.TotalSizeBytes += size
		info.TotalReclaimableBytes += reclaim
	}

	// Deep pass: `docker system df -v` lists every image/container/volume/
	// build-cache entry with per-object sizes. Best-effort — the summary above
	// stands alone if this fails (older daemon, truncation, etc.).
	if vout, verr := runCmd("docker", []string{"system", "df", "-v", "--format", "{{json .}}"}, p.timeout); verr == nil {
		populateDockerDetail(info, vout)
	} else {
		p.note("probe.docker.verbose", "docker system df -v", verr)
	}
	return info
}

// populateDockerDetail parses the single JSON object emitted by
// `docker system df -v --format '{{json .}}'` into typed per-object detail and
// derives the safe-prune hint counts. Docker emits every field as a string
// (including counts and bools), so the raw struct is all-string and we convert.
func populateDockerDetail(info *DockerInfo, raw []byte) {
	var v struct {
		Images []struct {
			ID, Repository, Tag, CreatedSince, Size, SharedSize, UniqueSize, Containers string
		}
		Containers []struct {
			ID, Names, Image, State, Status, Size, LocalVolumes, RunningFor string
		}
		Volumes []struct {
			Name, Driver, Mountpoint, Size, Links string
		}
		BuildCache []struct {
			ID, CacheType, Size, InUse, Shared, UsageCount, LastUsedSince string
		}
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return
	}

	for _, im := range v.Images {
		dangling := im.Repository == "<none>" || im.Tag == "<none>" || im.Repository == ""
		used := atoiSafe(im.Containers)
		img := DockerImage{
			ID: shortID(im.ID), Repository: im.Repository, Tag: im.Tag,
			CreatedSince: im.CreatedSince,
			SizeBytes:    parseDockerSize(im.Size),
			SharedBytes:  parseDockerSize(im.SharedSize),
			UniqueBytes:  parseDockerSize(im.UniqueSize),
			Containers:   used, Dangling: dangling,
		}
		info.ImageDetail = append(info.ImageDetail, img)
		if dangling {
			info.DanglingImages++
			info.UnusedImageBytes += img.UniqueBytes
		} else if used == 0 {
			info.UnusedImages++
			info.UnusedImageBytes += img.UniqueBytes
		}
	}
	for _, c := range v.Containers {
		rw, virt := parseContainerSize(c.Size)
		ct := DockerContainer{
			ID: shortID(c.ID), Names: c.Names, Image: c.Image,
			State: c.State, Status: c.Status, RWBytes: rw, VirtualBytes: virt,
			LocalVolumes: atoiSafe(c.LocalVolumes), CreatedSince: c.RunningFor,
		}
		info.ContainerDetail = append(info.ContainerDetail, ct)
		if c.State != "running" {
			info.StoppedContainers++
			info.StoppedContainerBytes += rw
		}
	}
	for _, vol := range v.Volumes {
		links := atoiSafe(vol.Links)
		dv := DockerVolume{
			Name: vol.Name, Driver: vol.Driver, Mountpoint: vol.Mountpoint,
			Links: links, SizeBytes: parseDockerSize(vol.Size),
		}
		info.VolumeDetail = append(info.VolumeDetail, dv)
		if links == 0 {
			info.UnusedVolumes++
			info.UnusedVolumeBytes += dv.SizeBytes
		}
	}
	for _, bc := range v.BuildCache {
		inUse := strings.EqualFold(strings.TrimSpace(bc.InUse), "true")
		e := DockerBuildCacheEntry{
			ID: bc.ID, CacheType: bc.CacheType, SizeBytes: parseDockerSize(bc.Size),
			InUse: inUse, Shared: strings.EqualFold(strings.TrimSpace(bc.Shared), "true"),
			UsageCount: atoiSafe(bc.UsageCount), LastUsedSince: bc.LastUsedSince,
		}
		info.BuildCacheDetail = append(info.BuildCacheDetail, e)
		if !inUse {
			info.IdleBuildCacheBytes += e.SizeBytes
		}
	}

	// Largest-first so an agent reading the top of each list sees the wins.
	sort.Slice(info.ImageDetail, func(i, j int) bool { return info.ImageDetail[i].SizeBytes > info.ImageDetail[j].SizeBytes })
	sort.Slice(info.ContainerDetail, func(i, j int) bool { return info.ContainerDetail[i].RWBytes > info.ContainerDetail[j].RWBytes })
	sort.Slice(info.VolumeDetail, func(i, j int) bool { return info.VolumeDetail[i].SizeBytes > info.VolumeDetail[j].SizeBytes })
	sort.Slice(info.BuildCacheDetail, func(i, j int) bool { return info.BuildCacheDetail[i].SizeBytes > info.BuildCacheDetail[j].SizeBytes })
}

func atoiSafe(s string) int { n, _ := strconv.Atoi(strings.TrimSpace(s)); return n }

// shortID trims a "sha256:" prefix and long hex digest to the 12-char form
// Docker shows in `docker images`, so report paths stay readable.
func shortID(id string) string {
	id = strings.TrimPrefix(id, "sha256:")
	if len(id) > 12 {
		id = id[:12]
	}
	return id
}

// parseContainerSize splits Docker's container Size string "0B (virtual 306MB)"
// into the writable-layer (rw) and virtual byte counts.
func parseContainerSize(s string) (rw, virtual uint64) {
	rw = parseDockerSize(s) // leading token is the writable layer
	if i := strings.Index(s, "virtual "); i >= 0 {
		rest := strings.TrimRight(strings.TrimSpace(s[i+len("virtual "):]), ")")
		virtual = parseDockerSize(rest)
	}
	return rw, virtual
}

// parseDockerSize parses values like "944.9MB", "0B", "365.9MB (38%)" into
// bytes. Returns 0 on failure.
func parseDockerSize(s string) uint64 {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, " "); i >= 0 {
		s = s[:i]
	}
	s = strings.ToUpper(s)
	// Trailing unit
	units := []struct {
		suffix string
		mult   float64
	}{
		{"TB", 1 << 40}, {"GB", 1 << 30}, {"MB", 1 << 20},
		{"KB", 1 << 10}, {"B", 1},
	}
	for _, u := range units {
		if strings.HasSuffix(s, u.suffix) {
			n, err := strconv.ParseFloat(strings.TrimSuffix(s, u.suffix), 64)
			if err != nil {
				return 0
			}
			return uint64(n * u.mult)
		}
	}
	return 0
}

// runAllProbes populates s.system and report.Docker using the configured
// probe context. Probes run concurrently because most of them are
// independent (different /var subtrees, different external commands).
// Cheap /proc reads always run; external commands gated by AllowExternal.
func (s *scanner) runAllProbes(r *Report) {
	p := &probeCtx{
		allowExternal: s.cfg.AllowExternal,
		timeout:       s.cfg.ProbeTimeout,
	}
	sys := SystemInfo{}
	sys.KernelRelease = probeKernel(p)
	sys.SwapFiles = probeSwap(p)
	sys.BootKernels = probeKernels(p, sys.KernelRelease)
	sys.BlockDevices = probeBlockDevices(p)
	sys.UnscannedMounts = probeUnscannedMounts(r.Volumes, s.rootDevs)

	// Heavy probes (directory walks + external commands) in parallel.
	var wg sync.WaitGroup
	run := func(fn func()) { wg.Add(1); go func() { defer wg.Done(); fn() }() }
	run(func() { sys.KernelModulesBytes = probeDirSize("/lib/modules") })
	run(func() { sys.JournalDiskUsageBytes = probeDirSize("/var/log/journal") })
	run(func() { sys.AptArchivesBytes = probeDirSize("/var/cache/apt/archives") })
	run(func() { sys.AptListsBytes = probeDirSize("/var/lib/apt/lists") })
	run(func() { sys.CoredumpsBytes = probeDirSize("/var/lib/systemd/coredump") })
	run(func() { sys.CrashReportsBytes = probeDirSize("/var/crash") })
	run(func() { sys.SnapMountsBytes = probeDirSize("/var/lib/snapd/snaps") })
	run(func() { sys.SnapPackages = probeSnap(p) })
	var dockerInfo *DockerInfo
	run(func() { dockerInfo = probeDocker(p) })
	wg.Wait()

	sys.ProbeErrors = p.errs
	r.System = sys
	r.Docker = dockerInfo
}

// -----------------------------------------------------------------------------
// Volumes
// -----------------------------------------------------------------------------

func readVolumes() []Volume {
	out := []Volume{}
	// /proc/self/mountinfo is the canonical source on Linux.
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return out
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 10 {
			continue
		}
		// mountinfo format: 36 35 98:0 /mnt1 /mnt/parent rw,...  - sep -  fstype source super_opts
		mountPoint := fields[4]
		// Find the separator " - "
		sep := -1
		for i, f := range fields {
			if f == "-" {
				sep = i
				break
			}
		}
		if sep < 0 || sep+2 >= len(fields) {
			continue
		}
		fstype := fields[sep+1]
		source := fields[sep+2]
		if pseudoFSTypes[fstype] {
			continue
		}
		if seen[mountPoint] {
			continue
		}
		seen[mountPoint] = true

		var st syscall.Statfs_t
		if err := syscall.Statfs(mountPoint, &st); err != nil {
			continue
		}
		total := st.Blocks * uint64(st.Bsize)
		free := st.Bavail * uint64(st.Bsize)
		used := total - free
		var pct float64
		if total > 0 {
			pct = float64(used) / float64(total) * 100
		}
		ro := strings.Contains(fields[5], "ro")
		out = append(out, Volume{
			Mountpoint: mountPoint, Device: source, FSType: fstype,
			TotalBytes: total, FreeBytes: free, UsedBytes: used, UsedPct: pct,
			Inodes: st.Files, InodesFree: st.Ffree, ReadOnly: ro,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UsedBytes > out[j].UsedBytes })
	return out
}

// -----------------------------------------------------------------------------
// Reporting
// -----------------------------------------------------------------------------

var homeRedactRE = regexp.MustCompile(`^/home/[^/]+`)
var rootHomeRedactRE = regexp.MustCompile(`^/root`)

func redact(p string) string {
	p = homeRedactRE.ReplaceAllString(p, "/home/<user>")
	p = rootHomeRedactRE.ReplaceAllString(p, "/root")
	return p
}

func (s *scanner) buildReport(start time.Time) *Report {
	r := &Report{
		SchemaVersion: "1.0",
		GeneratedAt:   time.Now().UTC(),
		DurationMS:    time.Since(start).Milliseconds(),
		Roots:         s.cfg.Roots,
		Volumes:       readVolumes(),
		Totals:        s.totals,
		Counters:      s.counters,
		Categories:    make(map[string][]DirEntry),
		Flags: map[string]any{
			"top_n": s.cfg.TopN, "stale_days": s.cfg.StaleDays,
			"recent_days": s.cfg.RecentDays, "workers": s.cfg.Workers,
			"cross_device": s.cfg.CrossDevice, "include_pseudo": s.cfg.IncludePseudo,
			"follow_symlink": s.cfg.FollowSymlink, "redact_home": s.cfg.RedactHome,
			"min_report_size": s.cfg.MinReportSize,
		},
	}
	host, _ := os.Hostname()
	r.Host = host
	r.HardlinkSavingsBytes = atomic.LoadUint64(&s.hardlinkSavings)

	// Promote subtree size to dir entries by summing descendants. allDirs is a
	// flat list; we need a tree rollup so a top-level directory reflects all
	// its children, not just the files immediately inside it.
	dirByPath := make(map[string]*DirEntry, len(s.allDirs))
	for _, d := range s.allDirs {
		dirByPath[d.Path] = d
	}
	// Sort by depth descending so when we add a child to its parent, the child
	// already has its subtree totals.
	sort.Slice(s.allDirs, func(i, j int) bool { return s.allDirs[i].Depth > s.allDirs[j].Depth })
	for _, d := range s.allDirs {
		parent := filepath.Dir(d.Path)
		if parent == d.Path {
			continue
		}
		if p, ok := dirByPath[parent]; ok {
			p.LogicalBytes += d.LogicalBytes
			p.AllocatedBytes += d.AllocatedBytes
			p.FileCount += d.FileCount
			p.DirCount += d.DirCount
			if d.AllocatedBytes > p.LargestChildBytes {
				p.LargestChildBytes = d.AllocatedBytes
				p.LargestChildPath = d.Path
			}
			if !d.NewestMTime.IsZero() && (p.NewestMTime.IsZero() || d.NewestMTime.After(p.NewestMTime)) {
				p.NewestMTime = d.NewestMTime
			}
			if !d.OldestMTime.IsZero() && (p.OldestMTime.IsZero() || d.OldestMTime.Before(p.OldestMTime)) {
				p.OldestMTime = d.OldestMTime
			}
			if !d.NewestATime.IsZero() && (p.NewestATime.IsZero() || d.NewestATime.After(p.NewestATime)) {
				p.NewestATime = d.NewestATime
			}
		}
	}

	// Top directories by allocated bytes (allocated reflects real disk use).
	allDirsCopy := make([]*DirEntry, 0, len(s.allDirs))
	for _, d := range s.allDirs {
		if d.AllocatedBytes >= s.cfg.MinReportSize {
			allDirsCopy = append(allDirsCopy, d)
		}
	}
	sort.Slice(allDirsCopy, func(i, j int) bool {
		return allDirsCopy[i].AllocatedBytes > allDirsCopy[j].AllocatedBytes
	})
	for i, d := range allDirsCopy {
		if i >= s.cfg.TopN {
			break
		}
		r.TopDirectories = append(r.TopDirectories, *maybeRedact(d, s.cfg.RedactHome))
	}

	// Leaf directories: same ranking, but suppress "passthrough" parents whose
	// allocated bytes are >=90% explained by a single child. The agent gets a
	// list of the narrowest dir that actually accounts for the disk use, so it
	// doesn't have to mentally dedupe `/a` vs `/a/b` vs `/a/b/c`.
	const passthroughRatio = 0.90
	isPassthrough := func(d *DirEntry) bool {
		if d.LargestChildBytes == 0 || d.AllocatedBytes == 0 {
			return false
		}
		return float64(d.LargestChildBytes)/float64(d.AllocatedBytes) >= passthroughRatio
	}
	for _, d := range allDirsCopy {
		if len(r.LeafDirectories) >= s.cfg.TopN {
			break
		}
		if d.Depth == 0 {
			// The scan root itself is always the biggest "dir" — agent
			// already knows that. Skip.
			continue
		}
		if isPassthrough(d) {
			continue
		}
		r.LeafDirectories = append(r.LeafDirectories, *maybeRedact(d, s.cfg.RedactHome))
	}

	// Categorize: tag the topmost ancestor only — if /a/.npm/_cacache is
	// inside /a/.npm and both match cache_npm, only /a/.npm is reported.
	// Iteration order must be parents-first (depth ascending) for this to
	// work, and we walk ancestor paths up to the scan root for each entry.
	dirsAsc := make([]*DirEntry, len(s.allDirs))
	copy(dirsAsc, s.allDirs)
	sort.Slice(dirsAsc, func(i, j int) bool { return dirsAsc[i].Depth < dirsAsc[j].Depth })
	// taggedByCat[cat] = set of paths already representing this category.
	taggedByCat := make(map[string]map[string]bool)
	hasAncestorTagged := func(path, cat string) bool {
		set := taggedByCat[cat]
		if set == nil {
			return false
		}
		cur := filepath.Dir(path)
		for {
			if set[cur] {
				return true
			}
			parent := filepath.Dir(cur)
			if parent == cur {
				return false
			}
			cur = parent
		}
	}
	for _, d := range dirsAsc {
		for _, c := range d.Categories {
			if hasAncestorTagged(d.Path, c) {
				continue
			}
			if taggedByCat[c] == nil {
				taggedByCat[c] = make(map[string]bool)
			}
			taggedByCat[c][d.Path] = true
			// Apply min-size filter to categories too — a 32 KB cache
			// directory is noise, an agent shouldn't waste tokens on it.
			if d.AllocatedBytes < s.cfg.MinReportSize {
				continue
			}
			r.Categories[c] = append(r.Categories[c], *maybeRedactDir(d, s.cfg.RedactHome))
		}
	}
	for c, list := range r.Categories {
		sort.Slice(list, func(i, j int) bool {
			return list[i].AllocatedBytes > list[j].AllocatedBytes
		})
		if len(list) > s.cfg.TopN {
			list = list[:s.cfg.TopN]
		}
		r.Categories[c] = list
	}

	// Files: top by size, stale, oldest, recent-and-big.
	allFiles := s.allFiles
	sort.Slice(allFiles, func(i, j int) bool {
		return allFiles[i].LogicalBytes > allFiles[j].LogicalBytes
	})
	for i, f := range allFiles {
		if i >= s.cfg.TopN {
			break
		}
		r.TopFiles = append(r.TopFiles, *maybeRedactFile(f, s.cfg.RedactHome))
	}

	// Stale: big AND atime older than stale_days. Sort by size.
	staleCut := time.Now().AddDate(0, 0, -s.cfg.StaleDays)
	stale := make([]*FileEntry, 0)
	for _, f := range allFiles {
		if f.LogicalBytes < 1<<20 { // <1MB not interesting
			continue
		}
		t := f.ATime
		if t.IsZero() {
			t = f.MTime
		}
		if t.Before(staleCut) {
			stale = append(stale, f)
		}
	}
	sort.Slice(stale, func(i, j int) bool { return stale[i].LogicalBytes > stale[j].LogicalBytes })
	for i, f := range stale {
		if i >= s.cfg.TopN {
			break
		}
		r.StaleFiles = append(r.StaleFiles, *maybeRedactFile(f, s.cfg.RedactHome))
	}

	// Oldest by mtime (any size > min).
	oldFiles := make([]*FileEntry, 0, len(allFiles))
	for _, f := range allFiles {
		if f.LogicalBytes >= 64<<10 { // skip trivial
			oldFiles = append(oldFiles, f)
		}
	}
	sort.Slice(oldFiles, func(i, j int) bool { return oldFiles[i].MTime.Before(oldFiles[j].MTime) })
	for i, f := range oldFiles {
		if i >= s.cfg.TopN {
			break
		}
		r.OldestFiles = append(r.OldestFiles, *maybeRedactFile(f, s.cfg.RedactHome))
	}

	// Recent big files (mtime newer than recent_days, sorted by size).
	recentCut := time.Now().AddDate(0, 0, -s.cfg.RecentDays)
	recent := make([]*FileEntry, 0)
	for _, f := range allFiles {
		if f.MTime.After(recentCut) && f.LogicalBytes >= 1<<20 {
			recent = append(recent, f)
		}
	}
	sort.Slice(recent, func(i, j int) bool { return recent[i].LogicalBytes > recent[j].LogicalBytes })
	for i, f := range recent {
		if i >= s.cfg.TopN {
			break
		}
		r.RecentFiles = append(r.RecentFiles, *maybeRedactFile(f, s.cfg.RedactHome))
	}

	// Security lists.
	for _, f := range s.worldW {
		r.WorldWritable = append(r.WorldWritable, *maybeRedactFile(f, s.cfg.RedactHome))
	}
	for _, f := range s.suidSGID {
		r.SetuidFiles = append(r.SetuidFiles, *maybeRedactFile(f, s.cfg.RedactHome))
	}
	for _, f := range s.sparse {
		r.LargeSparse = append(r.LargeSparse, *maybeRedactFile(f, s.cfg.RedactHome))
	}
	for _, p := range s.broken {
		if s.cfg.RedactHome {
			p = redact(p)
		}
		r.BrokenSymlinks = append(r.BrokenSymlinks, p)
	}

	// Owners.
	owners := make([]OwnerStat, 0, len(s.owners))
	for _, o := range s.owners {
		owners = append(owners, *o)
	}
	sort.Slice(owners, func(i, j int) bool { return owners[i].LogicalBytes > owners[j].LogicalBytes })
	r.Owners = owners

	// Extensions.
	exts := make([]ExtensionStat, 0, len(s.extStats))
	for _, e := range s.extStats {
		exts = append(exts, *e)
	}
	sort.Slice(exts, func(i, j int) bool { return exts[i].LogicalBytes > exts[j].LogicalBytes })
	if len(exts) > 50 {
		exts = exts[:50]
	}
	r.Extensions = exts

	r.Errors = s.errs

	// Populate system + docker probes last so they can see r.Volumes and
	// s.rootDevs (for unscanned-mount detection).
	s.runAllProbes(r)

	// Coverage summary — must run AFTER probes so unscanned_mounts is set.
	cov := Coverage{
		WalkedBytes: s.totals.AllocatedBytes,
		RanAsUID:    uint32(os.Geteuid()),
		RanAsRoot:   os.Geteuid() == 0,
	}
	denied := make(map[string]bool)
	for _, e := range s.errs {
		if e.Kind == "permission" {
			denied[e.Path] = true
		}
	}
	for p := range denied {
		cov.PermissionDeniedDirs = append(cov.PermissionDeniedDirs, p)
	}
	sort.Strings(cov.PermissionDeniedDirs)
	cov.PermissionDeniedCount = len(denied)
	for _, m := range r.System.UnscannedMounts {
		cov.UnscannedMountBytes += m.UsedBytes
	}
	cov.UnscannedMountCount = len(r.System.UnscannedMounts)
	cov.SkippedPseudoFSCount = int(s.counters.SkippedDirs)

	// Decide if the report is materially incomplete and craft a recommendation.
	switch {
	case cov.PermissionDeniedCount > 0 && !cov.RanAsRoot:
		cov.IsLikelyIncomplete = true
		cov.Recommendation = fmt.Sprintf(
			"%d directories were permission-denied (e.g. %s). Re-run with sudo for full coverage.",
			cov.PermissionDeniedCount, firstN(cov.PermissionDeniedDirs, 3))
	case cov.UnscannedMountBytes > 100<<20:
		cov.IsLikelyIncomplete = true
		cov.Recommendation = fmt.Sprintf(
			"%s of used data lives in %d mounts that were not crossed. Pass -cross-device to include them.",
			humanBytes(cov.UnscannedMountBytes), cov.UnscannedMountCount)
	}
	r.Coverage = cov
	return r
}

func firstN(s []string, n int) string {
	if len(s) <= n {
		return strings.Join(s, ", ")
	}
	return strings.Join(s[:n], ", ") + ", ..."
}

func maybeRedact(d *DirEntry, redactHome bool) *DirEntry {
	if !redactHome {
		return d
	}
	c := *d
	c.Path = redact(d.Path)
	return &c
}
func maybeRedactDir(d *DirEntry, redactHome bool) *DirEntry {
	return maybeRedact(d, redactHome)
}
func maybeRedactFile(f *FileEntry, redactHome bool) *FileEntry {
	if !redactHome {
		return f
	}
	c := *f
	c.Path = redact(f.Path)
	return &c
}

func appendUnique(s []string, v string) []string {
	for _, x := range s {
		if x == v {
			return s
		}
	}
	return append(s, v)
}

// -----------------------------------------------------------------------------
// Main
// -----------------------------------------------------------------------------

type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

func main() {
	var (
		roots         stringList
		out           = flag.String("out", "", "output file path; '-' forces stdout (default: timestamped file on a terminal, stdout when piped)")
		topN          = flag.Int("top", 50, "top-N entries per ranked list")
		staleDays     = flag.Int("stale-days", 180, "files unused this many days are stale")
		recentDays    = flag.Int("recent-days", 7, "files modified within this many days are 'recent'")
		minReport     = flag.String("min-dir", "1MB", "minimum directory allocated-size to surface (e.g. 1MB, 512KB, 1GB)")
		workers       = flag.Int("workers", runtime.NumCPU()*4, "concurrent directory walkers")
		crossDevice   = flag.Bool("cross-device", false, "cross mount-point boundaries from root")
		includePseudo = flag.Bool("include-pseudo", false, "do not skip /proc /sys /dev etc.")
		redactHome    = flag.Bool("redact-home", false, "replace /home/<u>/... with /home/<user>/...")
		maxErrors     = flag.Int("max-errors", 200, "cap on recorded scan errors")
		quiet         = flag.Bool("quiet", false, "suppress progress to stderr")
		pretty        = flag.Bool("pretty", true, "indent JSON output")
		noExternal    = flag.Bool("no-external", false, "skip external commands (docker, snap); /proc reads still happen")
		probeTimeout  = flag.Duration("probe-timeout", 10*time.Second, "hard timeout per external probe command")
	)
	flag.Var(&roots, "root", "root path to scan; may be repeated (default: /)")

	// Single-char shorthands for the most-used flags. Go's flag package accepts
	// both -flag and --flag spellings already, but it has no built-in short/long
	// pairing, so we register the common shortcuts explicitly. Each writes to
	// the same variable as its long form, so -o and -out are interchangeable.
	flag.Var(&roots, "r", "shorthand for -root")
	flag.StringVar(out, "o", "", "shorthand for -out")
	flag.IntVar(topN, "t", 50, "shorthand for -top")
	flag.IntVar(workers, "w", runtime.NumCPU()*4, "shorthand for -workers")
	flag.BoolVar(crossDevice, "c", false, "shorthand for -cross-device")
	flag.BoolVar(quiet, "q", false, "shorthand for -quiet")

	// Self-service skill install: fetch the packaged skill and drop it into the
	// Claude Code skills directory, then exit. Declared outside the aligned var
	// block above so adding it doesn't reflow that block.
	doInstallSkill := flag.Bool("install-skill", false, "install the diskscan Claude Code skill into ~/.claude/skills, then exit")

	// Custom usage block: stdlib's default just lists flags, which makes the
	// tool feel undocumented. This one explains what it does, what it
	// covers, and how to interpret the output. Both -h/-help/--help map to
	// it (stdlib accepts all three; we just override the printer).
	flag.Usage = func() {
		w := flag.CommandLine.Output()
		fmt.Fprintln(w, `diskscan — concurrent, security-aware disk usage scanner.

Emits a structured JSON report intended for a human or an agent to find
waste, archive candidates, and forgotten data. Read-only: only stats files,
never opens or modifies them.

USAGE
  diskscan [flags] [-root PATH ...]
  Flags accept either -flag or --flag. Common flags have single-char
  shortcuts: -r=-root  -o=-out  -t=-top  -w=-workers  -c=-cross-device  -q=-quiet.

COVERAGE NOTES (important — read before trusting numbers)
  * Hidden directories (.cache, .git, .npm, .local, ...) ARE walked.
  * Symlinks are NEVER followed. They're counted as symlinks, not traversed.
  * Mount points are NOT crossed by default. Other filesystems show up in
    system.unscanned_mounts with their used_bytes. Pass -cross-device to
    descend into them.
  * Pseudo-filesystems (/proc /sys /dev /run /snap) are skipped by default.
    Pass -include-pseudo to scan them (usually noise; /snap double-counts
    what's already in system.snap_mounts_bytes).
  * Without sudo, directories owned by root (/root, /var/lib/*, /opt/*,
    /etc/ssl/private, ...) will be permission-denied. They appear in
    coverage.permission_denied_dirs with no size. For full coverage:
        sudo ./diskscan -root / -out report.json
  * The "coverage" top-level field of the report tells you exactly what
    you DID NOT see, with a recommendation to re-run if material data was
    missed.

EXAMPLES
  # Full disk, write report
  sudo ./diskscan -root / -out report.json

  # Quick look at the busiest spots only
  ./diskscan -root / -min-dir 100MB -top 30 -out report.json

  # User-scope scan with stale-file threshold tuned for archive hunting
  ./diskscan -root "$HOME" -stale-days 90 -out home.json

  # Cross every mountpoint (NFS, USB drives, /boot, ...)
  sudo ./diskscan -root / -cross-device -out full.json

  # Skip external commands (docker/snap) — fully self-contained
  ./diskscan -root / -no-external -out offline.json

  # Install the diskscan Claude Code skill (binary + prompt + workflow)
  ./diskscan --install-skill

OUTPUT
  Writes a timestamped diskscan-report-<ts>.json when run in a terminal,
  or streams JSON to stdout when piped/redirected. Override with -out PATH;
  use -out - to force stdout. Top-level fields documented in README.md.
  Start agents at coverage → volumes → leaf_directories → categories →
  system → docker. See diskscan-prompt.md for an agent prompt block, and
  AGENT_WORKFLOW.md for the full typed playbook.

FLAGS`)
		flag.PrintDefaults()
	}

	// A bare `diskscan` (no flags) or an explicit `diskscan help` should print
	// usage rather than silently launching a multi-minute scan of / — the
	// latter is surprising and, on a terminal, would flood it with JSON.
	if len(os.Args) == 1 {
		flag.Usage()
		os.Exit(0)
	}

	flag.Parse()

	// `flag` treats non-dash words as positional args and otherwise ignores
	// them, so `diskscan help` used to fall through and start a scan. Catch a
	// leading `help` as a usage request, and reject any other stray argument
	// (diskscan takes only flags) instead of quietly proceeding.
	if extra := flag.Args(); len(extra) > 0 {
		if extra[0] == "help" {
			flag.Usage()
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "unexpected argument %q — diskscan takes only flags (try -h)\n", extra[0])
		os.Exit(2)
	}

	if *doInstallSkill {
		if err := installSkill(); err != nil {
			fmt.Fprintf(os.Stderr, "install-skill: %v\n", err)
			os.Exit(1)
		}
		os.Exit(0)
	}

	if len(roots) == 0 {
		roots = stringList{"/"}
	}

	min, err := parseSize(*minReport)
	if err != nil {
		fmt.Fprintf(os.Stderr, "bad -min-dir: %v\n", err)
		os.Exit(2)
	}

	cfg := Config{
		Roots: roots, OutPath: *out, TopN: *topN, StaleDays: *staleDays,
		RecentDays: *recentDays, MinReportSize: min, Workers: *workers,
		CrossDevice: *crossDevice, IncludePseudo: *includePseudo,
		RedactHome: *redactHome, MaxErrors: *maxErrors, Quiet: *quiet,
		AllowExternal: !*noExternal, ProbeTimeout: *probeTimeout,
	}

	start := time.Now()
	s := newScanner(cfg)
	for _, r := range roots {
		abs, err := filepath.Abs(r)
		if err != nil {
			fmt.Fprintf(os.Stderr, "abs(%s): %v\n", r, err)
			continue
		}
		if !*quiet {
			fmt.Fprintf(os.Stderr, "scanning %s ...\n", abs)
		}
		s.walk(abs)
	}

	report := s.buildReport(start)

	// Resolve where the report goes. Best practice: don't dump a large JSON
	// blob into an interactive terminal. With no -out and stdout being a TTY,
	// write a timestamped file and tell the user where. When stdout is piped
	// or redirected, honor it so `diskscan ... | jq` still works. `-out -`
	// forces stdout explicitly.
	outPath := *out
	switch {
	case outPath == "-":
		outPath = ""
	case outPath == "":
		if fi, _ := os.Stdout.Stat(); fi != nil && fi.Mode()&os.ModeCharDevice != 0 {
			outPath = "diskscan-report-" + start.Format("20060102-150405") + ".json"
		}
	}

	var encoder *json.Encoder
	var f *os.File
	if outPath == "" {
		encoder = json.NewEncoder(os.Stdout)
	} else {
		f, err = os.Create(outPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "open %s: %v\n", outPath, err)
			os.Exit(1)
		}
		defer f.Close()
		encoder = json.NewEncoder(f)
	}
	if *pretty {
		encoder.SetIndent("", "  ")
	}
	if err := encoder.Encode(report); err != nil {
		fmt.Fprintf(os.Stderr, "encode: %v\n", err)
		os.Exit(1)
	}
	if !*quiet {
		fmt.Fprintf(os.Stderr,
			"done in %dms — %d dirs, %d files, %s logical, %s allocated, %d errors\n",
			report.DurationMS, report.Totals.DirCount, report.Totals.FileCount,
			humanBytes(report.Totals.LogicalBytes), humanBytes(report.Totals.AllocatedBytes),
			len(report.Errors))
		if outPath != "" {
			fmt.Fprintf(os.Stderr, "report written to %s\n", outPath)
		}
	}
}

// installSkill downloads the packaged diskscan Claude Code skill and unpacks it
// into the skills directory (~/.claude/skills by default), so `diskscan
// --install-skill` makes the skill available with no other tooling. Pure
// stdlib (net/http + archive/zip). Honors DISKSCAN_REPO / DISKSCAN_REF and
// CLAUDE_SKILLS_DIR for overrides.
func installSkill() error {
	repo := envOr("DISKSCAN_REPO", "ab0t-com/diskscan")
	ref := envOr("DISKSCAN_REF", "main")
	url := fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/dist/diskscan-skill.zip", repo, ref)

	dest := os.Getenv("CLAUDE_SKILLS_DIR")
	if dest == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("cannot locate home directory: %w", err)
		}
		dest = filepath.Join(home, ".claude", "skills")
	}

	fmt.Fprintf(os.Stderr, "downloading %s\n", url)
	resp, err := http.Get(url)
	if err != nil {
		return fmt.Errorf("download failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: HTTP %d (is dist/diskscan-skill.zip committed on %q?)", resp.StatusCode, ref)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("reading download: %w", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("not a valid zip: %w", err)
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	root := filepath.Clean(dest)
	for _, f := range zr.File {
		target := filepath.Join(dest, f.Name)
		// zip-slip guard: every entry must stay within dest.
		if target != root && !strings.HasPrefix(target, root+string(os.PathSeparator)) {
			return fmt.Errorf("unsafe path in archive: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		mode := f.Mode()
		if mode == 0 {
			mode = 0o644
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		out.Close()
		if err != nil {
			return err
		}
	}
	// The scanner binary must stay executable even if the zip lost the bit.
	_ = os.Chmod(filepath.Join(dest, "diskscan", "assets", "diskscan"), 0o755)

	fmt.Fprintf(os.Stderr, "installed skill -> %s\n", filepath.Join(dest, "diskscan"))
	fmt.Fprintln(os.Stderr, "Open a new Claude Code session and ask it to scan your disk.")
	return nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func parseSize(s string) (uint64, error) {
	s = strings.TrimSpace(strings.ToUpper(s))
	mult := uint64(1)
	switch {
	case strings.HasSuffix(s, "TB"):
		mult, s = 1<<40, strings.TrimSuffix(s, "TB")
	case strings.HasSuffix(s, "GB"):
		mult, s = 1<<30, strings.TrimSuffix(s, "GB")
	case strings.HasSuffix(s, "MB"):
		mult, s = 1<<20, strings.TrimSuffix(s, "MB")
	case strings.HasSuffix(s, "KB"):
		mult, s = 1<<10, strings.TrimSuffix(s, "KB")
	case strings.HasSuffix(s, "B"):
		s = strings.TrimSuffix(s, "B")
	}
	n, err := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0, err
	}
	return n * mult, nil
}

func humanBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
