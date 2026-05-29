<p align="center">
  <img src="assets/hero.jpeg" alt="diskscan — a hand placing a survey-orange flag on a topographic map marked vol-0467…, with the diskscan wordmark at lower right" width="880">
</p>

<h1 align="center">diskscan</h1>

<p align="center"><em>a field survey for your disk</em></p>

---

Single-binary Go scanner that walks one or more filesystem roots and emits a
structured JSON report. The report is designed to be **consumed by an agent**:
it ranks the biggest consumers, flags stale/forgotten data, surfaces security
red flags, and rolls up usage by owner, extension, and waste category.

The disk is leaking? Run this, hand the JSON to an agent, ask "what can I
delete." That's the loop.

## Install

One-liner, verified against `CHECKSUMS.txt` committed in the repo:

```sh
curl -fsSL https://raw.githubusercontent.com/ab0t-com/diskscan/main/install.sh | bash
```

Recommended for compliance / audit contexts — download, review, then run:

```sh
curl -fsSL https://raw.githubusercontent.com/ab0t-com/diskscan/main/install.sh -o install.sh
less install.sh
bash install.sh
```

What it does:

- Fetches `diskscan` and `CHECKSUMS.txt` from raw.githubusercontent.com over HTTPS only (`--proto =https --tlsv1.2`).
- Verifies SHA-256. Aborts on mismatch.
- Installs to `~/.local/bin/diskscan` (per-user, no sudo).
- Idempotent — re-running with the same hash exits success without overwriting.
- Refuses to run as root unless `--allow-root` is passed.
- Cleans up its temp dir on every exit path.

Flags: `--ref TAG`, `--prefix DIR`, `--dry-run`, `--uninstall`,
`--no-verify`, `--force`, `--allow-root`. See `./install.sh --help`.

The binary in the repo is **linux/amd64**. For other platforms, build from
source (next section).

## Build from source

```sh
./rebuild.sh        # equivalent to `go build -o diskscan diskscan.go`
./regen-checksums.sh  # maintainer-only: refresh CHECKSUMS.txt before pushing
```

Or directly: `go build -o diskscan diskscan.go`.

Pure stdlib. Linux is fully supported (uses `/proc/self/mountinfo` and
`syscall.Stat_t` for uid/gid/atime/ctime). It will compile on macOS but the
volume list and some stat fields will be empty.

For full usage info: `./diskscan --help` (or `-h` / `-help`).

## Run

```sh
# Scan everything on the root device, write JSON to report.json
./diskscan -root / -out report.json

# Scan just a user's home, descend across mounts, smaller minimum
./diskscan -root /home/alice -cross-device -min-dir 256KB -out alice.json

# Scan multiple roots
./diskscan -root /var -root /opt -out combined.json
```

### Flags

Every flag accepts both `-flag` and `--flag` spelling. The common ones have
single-char shortcuts: `-r`=`-root`, `-o`=`-out`, `-t`=`-top`, `-w`=`-workers`,
`-c`=`-cross-device`, `-q`=`-quiet`.

| Flag | Default | Meaning |
|---|---|---|
| `-root` | `/` | Scan root. Repeatable. |
| `-out` | auto | JSON output path. Defaults to a timestamped `diskscan-report-<ts>.json` when run in a terminal, or stdout when piped/redirected. Use `-out -` to force stdout. |
| `-top` | `50` | Length of each ranked list. |
| `-stale-days` | `180` | Files unused this long count as stale (by atime). |
| `-recent-days` | `7` | Recently-modified window for the "recent big files" list. |
| `-min-dir` | `1MB` | Suppress directories smaller than this in top lists. Accepts `B/KB/MB/GB/TB`. |
| `-workers` | `4×CPU` | Concurrent directory walkers. |
| `-cross-device` | `false` | Cross mount-point boundaries. Off by default to keep results sane. |
| `-include-pseudo` | `false` | Include `/proc`, `/sys`, `/dev`, `/snap`, etc. (almost never wanted.) |
| `-redact-home` | `false` | Replace `/home/<user>/...` with `/home/<user>/...` in output paths. |
| `-max-errors` | `200` | Cap on recorded permission/stat errors. |
| `-quiet` | `false` | Suppress stderr progress line. |
| `-pretty` | `true` | Indent JSON. |
| `-no-external` | `false` | Skip `docker` / `snap` CLI calls. /proc reads still happen. |
| `-probe-timeout` | `10s` | Hard timeout per external probe command. |

### What gets scanned (and what doesn't)

- **Hidden directories are scanned.** `.cache`, `.git`, `.npm`, `.local`,
  `.claude`, `.nvm` and friends all appear in the report if they pass the
  `-min-dir` size filter. They're treated identically to non-hidden dirs.
- **Symlinks are never followed.** They're counted as symlinks. No cycle
  risk.
- **Mount points are not crossed by default.** Other filesystems (NFS,
  external drives, `/boot`) appear in `system.unscanned_mounts` with their
  `used_bytes` so the agent at least knows they exist. Pass `-cross-device`
  to descend into them.
- **Pseudo-filesystems are skipped** by default (`/proc`, `/sys`, `/dev`,
  `/run`, `/snap` and cgroup/bpf/debugfs mounts). `/snap` in particular
  would just double-count what's already in `system.snap_mounts_bytes`.
- **Without sudo, root-owned dirs are permission-denied** (`/root`,
  `/var/lib/*`, `/opt/*`, parts of `/etc`, ...). The full list ends up in
  `coverage.permission_denied_dirs` and `coverage.recommendation` will tell
  you to re-run with sudo if material data is missing. The `coverage`
  field is the **first thing an agent should read** — it tells you exactly
  what you're not seeing.

### Safety notes

- **Never follows symlinks.** Symlinked dirs are counted as symlinks, not
  traversed — no cycle risk, no double counting.
- **Never reads file contents.** It only `lstat`s. No file body ever leaves
  the disk.
- **Skips pseudo-filesystems by default** (`/proc`, `/sys`, `/dev`, `/run`,
  `/snap`, cgroup/bpf/debugfs mounts).
- **Does not cross mount points by default** — a scan rooted at `/` will not
  descend into a 10TB NFS mount unless you pass `-cross-device`.
- Permission errors are collected (capped) and reported, never fatal. Running
  as a non-root user is perfectly fine; you just see less.

## Report schema (v1.0)

Top-level fields the agent should care about, in rough order of usefulness for
"find the waste":

| Field | What's in it |
|---|---|
| `coverage` | **Read this first.** What was and wasn't scanned: bytes walked, permission-denied dir list, unscanned-mount bytes, ran-as-root flag, an explicit recommendation if the report is materially incomplete. |
| `volumes` | Mount table with total/free/used per filesystem. The starting point. |
| `totals` | Aggregate file/dir counts and logical vs allocated bytes for the scanned tree. |
| `top_directories` | Directories ranked by allocated bytes (subtree rollup). Includes nested parents — use `leaf_directories` for a deduped view. |
| `leaf_directories` | Same ranking as `top_directories` but suppresses "passthrough" parents whose size is ≥90% explained by a single child. The narrowest dir that actually explains the disk use. **Start here.** |
| `top_files` | Files ranked by logical size. |
| `stale_files` | Big files (≥1 MB) whose atime is older than `-stale-days`. Prime delete/archive targets. |
| `oldest_files` | Files ranked by mtime ascending. Forgotten data. |
| `recently_modified` | Big files modified within `-recent-days`. Often where the *new* growth is. |
| `categories` | Map of waste-category → ranked dir list (`build_artifact_node`, `cache_*`, `vcs_git`, `logs`, `tmp_dir`, `docker_state`, `trash`, ...). |
| `owners` | uid → total bytes/files. Useful on multi-user boxes. |
| `extensions` | File extension → total bytes/files. Surfaces "you have 9GB of `.log`". |
| `world_writable` | Regular files with the world-write bit set. Security review. |
| `setuid_setgid` | Files with setuid/setgid bits. Security review. |
| `broken_symlinks` | Dangling links. |
| `large_sparse_files` | Logical ≥ 4× allocated, ≥ 16 MB. Often VM images, DB files. |
| `errors` | Capped list of stat/readdir failures with kind (`permission` / `stat` / `readdir`). |
| `counters` | Walked dirs, skipped dirs, permission errors, other errors. |
| `hardlink_savings_bytes` | Bytes the scanner would have double-counted if each hardlinked path were tallied. Tells the agent "deleting one of N hardlinks won't reclaim its size until the last link is removed." |
| `system` | Non-walk system signals: kernel release, swap files, installed kernels in `/boot`, kernel modules size, systemd journal disk usage, APT cache/lists size, snap package list + snap mount bytes, unscanned mounts (mountpoints we skipped), block devices from `/proc/partitions`, coredump/crash report sizes. |
| `docker` | Deep Docker disk analysis. Summary buckets from `docker system df` (images / containers / volumes / build cache, total + reclaimable) **plus** per-object detail from `docker system df -v`: every image (with unique vs shared bytes and whether any container uses it), container (writable-layer size, state), volume (refcount via `links`, size), and build-cache entry (in-use, size). Also pre-computed safe-prune hints (`dangling_images`, `unused_images`, `unused_volume_bytes`, `idle_build_cache_bytes`, …). Absent if `docker` is not in PATH or the daemon is unreachable. Suppress with `-no-external`. |

### Typed schema

Compact TypeScript-style declaration of the full report shape. Every field
emitted by `diskscan` is listed; nothing is omitted from the wire format
unless tagged `?` here.

```typescript
type Report = {
  schema_version: "1.0"
  generated_at:   string        // ISO-8601 UTC
  duration_ms:    number
  host:           string
  roots:          string[]
  flags:          Record<string, unknown>   // the CLI flags used for this run

  // What was and wasn't scanned. READ THIS FIRST.
  coverage: {
    walked_bytes:            number
    permission_denied_dirs:  string[]
    permission_denied_count: number
    unscanned_mount_bytes:   number
    unscanned_mount_count:   number
    skipped_pseudo_fs_count: number
    ran_as_uid:              number
    ran_as_root:             boolean
    is_likely_incomplete:    boolean
    recommendation?:         string
  }

  // Per-filesystem total/used/free.
  volumes: Volume[]

  // Sum of file sizes (logical) and 512*blocks (allocated) across the walk.
  totals: {
    logical_bytes:   number
    allocated_bytes: number
    file_count:      number
    dir_count:       number
    symlink_count:   number
    other_count:     number
  }

  counters: {
    walked_dirs:       number
    skipped_dirs:      number
    permission_errors: number
    other_errors:      number
  }

  hardlink_savings_bytes: number   // bytes saved by counting each inode once

  // Ranked dir lists. top_directories includes nested parents;
  // leaf_directories filters out "passthrough" parents whose size is
  // >=90% explained by a single child.
  top_directories:  DirEntry[]
  leaf_directories: DirEntry[]

  // Ranked file lists.
  top_files:          FileEntry[]
  stale_files:        FileEntry[]   // big files with atime older than -stale-days
  oldest_files:       FileEntry[]   // smallest mtime first
  recently_modified:  FileEntry[]   // big files modified within -recent-days

  // Security surfaces (skip during cleanup tasks unless asked).
  world_writable:     FileEntry[]
  setuid_setgid:      FileEntry[]
  broken_symlinks:    string[]
  large_sparse_files: FileEntry[]   // logical >= 4x allocated AND >= 16 MB

  // Waste category -> ranked dir list.
  // Known keys: backups, cache_generic, cache_npm, cache_pip,
  // cache_go_build, cache_go_mod, cache_yarn, cache_system,
  // build_artifact_node, build_artifact_python, build_artifact_generic,
  // build_artifact_rust_or_java, build_artifact_next, build_artifact_nuxt,
  // build_cache_gradle, build_cache_maven, build_cache_cargo,
  // vendored_deps, logs, tmp_dir, trash, vcs_git, vcs_hg, vcs_svn,
  // docker_state, container_state, crash_reports.
  categories: Record<string, DirEntry[]>

  owners:     { uid: number; name: string; logical_bytes: number; file_count: number }[]
  extensions: { ext: string; logical_bytes: number; file_count: number }[]

  errors: { path: string; err: string; kind: "permission" | "stat" | "readdir" | "other" }[]

  system: {
    kernel_release?:          string
    kernel_modules_bytes:     number
    journal_disk_usage_bytes: number
    apt_archives_bytes:       number
    apt_lists_bytes:          number
    snap_mounts_bytes:        number
    coredumps_bytes:          number
    crash_reports_bytes:      number
    swap_files?:        { path: string; type: string; size_kb: number; used_kb: number; priority: number }[]
    boot_kernels?:      { path: string; version: string; size_bytes: number; mtime: string; in_use: boolean }[]
    snap_packages?:     { name: string; version: string; revision: string; tracking?: string; publisher?: string }[]
    unscanned_mounts?:  Volume[]
    block_devices?:     { major: number; minor: number; name: string; size_kb: number }[]
    probe_errors?:      { path: string; err: string; kind: string }[]
  }

  docker?: {
    available:               boolean
    error?:                  string
    images:                  DockerDF
    containers:              DockerDF
    local_volumes:           DockerDF
    build_cache:             DockerDF
    total_size_bytes:        number
    total_reclaimable_bytes: number

    // Deep per-object detail from `docker system df -v`, each sorted
    // largest-first. Absent if the verbose probe failed.
    image_detail?:       DockerImage[]
    container_detail?:   DockerContainer[]
    volume_detail?:      DockerVolume[]
    build_cache_detail?: DockerBuildCacheEntry[]

    // Pre-computed safe-prune hints (so an agent need not re-derive them).
    // Each *_bytes is the disk a prune of that class would reclaim.
    dangling_images:         number   // untagged → `docker image prune`
    unused_images:           number   // tagged but no container → `docker image prune -a`
    unused_image_bytes:      number   // unique bytes of dangling+unused images
    stopped_containers:      number   // → `docker container prune`
    stopped_container_bytes: number   // writable layers of non-running containers
    unused_volumes:          number   // links==0 → `docker volume prune` (REVIEW: may hold data)
    unused_volume_bytes:     number
    idle_build_cache_bytes:  number   // not-in-use cache → `docker builder prune`
  }
}

type DockerImage = {
  id: string; repository: string; tag: string; created_since?: string
  size_bytes: number; shared_bytes: number
  unique_bytes: number    // bytes freed if THIS image is removed
  containers: number      // containers using it; 0 = unused
  dangling: boolean       // untagged <none> layer
}

type DockerContainer = {
  id: string; names: string; image: string
  state: string; status?: string         // running | exited | created | paused | dead
  rw_bytes: number        // writable layer; freed on `docker rm`
  virtual_bytes: number; local_volumes: number; created_since?: string
}

type DockerVolume = {
  name: string; driver?: string; mountpoint?: string
  links: number           // containers referencing it; 0 = unused
  size_bytes: number
}

type DockerBuildCacheEntry = {
  id: string; cache_type?: string; size_bytes: number
  in_use: boolean; shared: boolean; usage_count: number; last_used_since?: string
}

type Volume = {
  mountpoint:   string
  device:       string
  fstype:       string
  total_bytes:  number
  free_bytes:   number
  used_bytes:   number
  used_pct:     number
  inodes_total: number
  inodes_free:  number
  read_only:    boolean
}

type DirEntry = {
  path:            string
  // Subtree totals (this dir + all descendants).
  logical_bytes:   number
  allocated_bytes: number
  file_count:      number
  dir_count:       number
  // Direct contents only (no descendants). Compare with subtree to tell
  // "this dir has 5 GB but only because of one subfolder" vs "this dir
  // itself holds 5 GB of loose files".
  own_logical_bytes:   number
  own_allocated_bytes: number
  own_file_count:      number
  // Immediate child that contributes most. Lets an agent navigate down a
  // heavy branch in one hop.
  largest_child_path?:  string
  largest_child_bytes?: number
  depth:        number
  owner_uid:    number
  owner_name:   string
  group_gid:    number
  group_name:   string
  mode:         string         // e.g. "drwxr-xr-x"
  mtime:        string         // ISO-8601
  newest_mtime?: string
  oldest_mtime?: string
  newest_atime?: string
  categories?:   string[]
}

type FileEntry = {
  path:            string
  logical_bytes:   number
  allocated_bytes: number
  owner_uid:       number
  owner_name:      string
  group_gid:       number
  group_name:      string
  mode:            string
  mtime:           string
  atime:           string
  ctime:           string
  age_days:        number      // now - mtime
  unused_days:     number      // now - atime
  ext?:            string
  category?:       string
  hardlink_count?: number      // st.Nlink; >1 means file shares blocks
  hardlink_dedup?: boolean     // true on every occurrence except the first
}

type DockerDF = {
  total:             number
  active:            number
  size_bytes:        number
  reclaimable_bytes: number
}
```

### Sample output (abridged)

A real report condensed to one entry per ranked list. Paths sanitised;
values otherwise verbatim from a typical Linux/EC2 host.

```json
{
  "schema_version": "1.0",
  "generated_at": "2026-05-25T04:38:00Z",
  "duration_ms": 25340,
  "host": "example-host",
  "roots": ["/"],
  "flags": {
    "top_n": 50, "stale_days": 180, "recent_days": 7,
    "workers": 16, "cross_device": false, "include_pseudo": false,
    "redact_home": false, "min_report_size": 10485760
  },
  "coverage": {
    "walked_bytes": 15899627520,
    "permission_denied_dirs": [],
    "permission_denied_count": 0,
    "unscanned_mount_bytes": 240821760,
    "unscanned_mount_count": 6,
    "skipped_pseudo_fs_count": 11,
    "ran_as_uid": 0,
    "ran_as_root": true,
    "is_likely_incomplete": false
  },
  "volumes": [
    {
      "mountpoint": "/", "device": "/dev/root", "fstype": "ext4",
      "total_bytes": 19682557952, "free_bytes": 3617333248,
      "used_bytes": 16065224704, "used_pct": 81.6,
      "inodes_total": 2490368, "inodes_free": 2234932,
      "read_only": false
    }
  ],
  "totals": {
    "logical_bytes": 14620000000, "allocated_bytes": 14808000000,
    "file_count": 215215, "dir_count": 33537,
    "symlink_count": 51, "other_count": 0
  },
  "counters": {
    "walked_dirs": 33538, "skipped_dirs": 11,
    "permission_errors": 0, "other_errors": 0
  },
  "hardlink_savings_bytes": 434110464,
  "top_directories": [
    {
      "path": "/home/alice",
      "logical_bytes": 7562000000, "allocated_bytes": 7561000000,
      "file_count": 76000, "dir_count": 13035,
      "own_logical_bytes": 376832, "own_allocated_bytes": 376832, "own_file_count": 14,
      "largest_child_path": "/home/alice/projects/api",
      "largest_child_bytes": 2054111232,
      "depth": 2, "owner_uid": 1000, "owner_name": "alice",
      "group_gid": 1000, "group_name": "alice",
      "mode": "drwxr-xr-x", "mtime": "2026-05-25T03:05:56Z",
      "newest_mtime": "2026-05-25T03:05:56Z",
      "oldest_mtime": "2023-08-12T11:21:00Z",
      "newest_atime": "2026-05-25T03:05:56Z"
    }
  ],
  "leaf_directories": [
    {
      "path": "/home/alice/projects/api",
      "allocated_bytes": 2054111232, "own_allocated_bytes": 20480,
      "largest_child_path": "/home/alice/projects/api/data",
      "largest_child_bytes": 1037402112,
      "owner_name": "alice", "mode": "drwxr-xr-x",
      "mtime": "2026-05-25T03:05:56Z", "depth": 3,
      "logical_bytes": 2050000000, "file_count": 6028, "dir_count": 412,
      "own_logical_bytes": 20480, "own_file_count": 2,
      "owner_uid": 1000, "group_gid": 1000, "group_name": "alice"
    }
  ],
  "top_files": [
    {
      "path": "/home/alice/.local/share/claude/versions/2.1.150",
      "logical_bytes": 238524112, "allocated_bytes": 238530560,
      "owner_uid": 1000, "owner_name": "alice",
      "group_gid": 1000, "group_name": "alice",
      "mode": "-rwxr-xr-x",
      "mtime": "2026-05-24T06:52:00Z",
      "atime": "2026-05-25T02:32:58Z",
      "ctime": "2026-05-24T06:52:00Z",
      "age_days": 1, "unused_days": 0,
      "hardlink_count": 1
    }
  ],
  "stale_files": [
    {
      "path": "/home/alice/backup/jan26/big-export.jsonl",
      "logical_bytes": 137000000, "allocated_bytes": 137000000,
      "owner_uid": 1000, "owner_name": "alice",
      "group_gid": 1000, "group_name": "alice",
      "mode": "-rw-r--r--",
      "mtime": "2026-01-15T10:00:00Z",
      "atime": "2026-01-15T10:00:00Z",
      "ctime": "2026-01-15T10:00:00Z",
      "age_days": 130, "unused_days": 130, "ext": ".jsonl"
    }
  ],
  "categories": {
    "backups": [
      { "path": "/home/alice/backup", "allocated_bytes": 1296867328,
        "logical_bytes": 1296000000, "file_count": 10144, "dir_count": 412,
        "own_logical_bytes": 110592, "own_allocated_bytes": 110592, "own_file_count": 3,
        "depth": 2, "owner_uid": 1000, "owner_name": "alice",
        "group_gid": 1000, "group_name": "alice", "mode": "drwxr-xr-x",
        "mtime": "2026-04-26T00:00:00Z", "categories": ["backups"] }
    ],
    "cache_npm": [
      { "path": "/home/alice/.npm", "allocated_bytes": 685170688,
        "logical_bytes": 685000000, "file_count": 12000, "dir_count": 1500,
        "own_logical_bytes": 0, "own_allocated_bytes": 0, "own_file_count": 0,
        "depth": 2, "owner_uid": 1000, "owner_name": "alice",
        "group_gid": 1000, "group_name": "alice", "mode": "drwxr-xr-x",
        "mtime": "2026-05-09T12:20:07Z", "categories": ["cache_npm"] }
    ],
    "cache_go_build": [
      { "path": "/home/alice/.cache/go-build", "allocated_bytes": 633327616,
        "logical_bytes": 633000000, "file_count": 8000, "dir_count": 256,
        "own_logical_bytes": 8192, "own_allocated_bytes": 8192, "own_file_count": 1,
        "depth": 3, "owner_uid": 1000, "owner_name": "alice",
        "group_gid": 1000, "group_name": "alice", "mode": "drwxr-xr-x",
        "mtime": "2026-05-25T03:05:56Z", "categories": ["cache_go_build"] }
    ]
  },
  "owners": [
    { "uid": 1000, "name": "alice", "logical_bytes": 7340536793, "file_count": 75944 },
    { "uid": 0,    "name": "root",  "logical_bytes": 7282000000, "file_count": 119271 }
  ],
  "extensions": [
    { "ext": ".so",   "logical_bytes": 1200000000, "file_count":  5400 },
    { "ext": ".log",  "logical_bytes":  980000000, "file_count":   315 },
    { "ext": ".gz",   "logical_bytes":  410000000, "file_count":  2100 }
  ],
  "system": {
    "kernel_release": "6.17.0-1013-aws",
    "kernel_modules_bytes": 80802260,
    "journal_disk_usage_bytes": 1149239296,
    "apt_archives_bytes": 0,
    "apt_lists_bytes": 255038303,
    "snap_mounts_bytes": 316174336,
    "coredumps_bytes": 0,
    "crash_reports_bytes": 0,
    "swap_files": [
      { "path": "/swapfile", "type": "file",
        "size_kb": 2097148, "used_kb": 1297332, "priority": -2 }
    ],
    "boot_kernels": [
      { "path": "/boot/vmlinuz-6.17.0-1013-aws", "version": "6.17.0-1013-aws",
        "size_bytes": 16574536, "mtime": "2026-04-24T14:25:35Z", "in_use": true },
      { "path": "/boot/vmlinuz-6.17.0-1012-aws", "version": "6.17.0-1012-aws",
        "size_bytes": 16574536, "mtime": "2026-04-06T14:13:01Z", "in_use": false }
    ],
    "snap_packages": [
      { "name": "core22", "version": "20260225", "revision": "2411",
        "tracking": "latest/stable", "publisher": "canonical**" }
    ],
    "unscanned_mounts": [
      { "mountpoint": "/boot", "device": "/dev/xvda16", "fstype": "ext4",
        "total_bytes": 923156480, "free_bytes": 688734208,
        "used_bytes": 234422272, "used_pct": 25.4,
        "inodes_total": 58496, "inodes_free": 57891, "read_only": false }
    ],
    "block_devices": [
      { "major": 202, "minor": 0,  "name": "xvda",  "size_kb": 20971520 },
      { "major": 202, "minor": 1,  "name": "xvda1", "size_kb": 19921903 }
    ]
  },
  "docker": {
    "available": true,
    "images":        { "total": 8, "active": 4, "size_bytes": 990799462, "reclaimable_bytes": 383673958 },
    "containers":    { "total": 5, "active": 5, "size_bytes": 0,         "reclaimable_bytes": 0 },
    "local_volumes": { "total": 4, "active": 2, "size_bytes": 474166067, "reclaimable_bytes": 98078 },
    "build_cache":   { "total": 48,"active": 0, "size_bytes": 0,         "reclaimable_bytes": 0 },
    "total_size_bytes": 1464965529,
    "total_reclaimable_bytes": 383772036
  },
  "world_writable": [],
  "setuid_setgid": [],
  "broken_symlinks": [],
  "large_sparse_files": [],
  "oldest_files": [],
  "recently_modified": [],
  "errors": []
}
```

> Reports in this repo's `.gitignore` are stripped of real paths; this
> sample is the canonical reference for the JSON shape consumers should
> expect.

### Per-entry fields

`DirEntry` and `FileEntry` both include: `path`, `logical_bytes`,
`allocated_bytes`, `owner_uid`/`owner_name`, `group_gid`/`group_name`, `mode`,
`mtime`. Files additionally have `atime`, `ctime`, `age_days`, `unused_days`,
`ext`, `category`. Directories additionally include `file_count`, `dir_count`,
and subtree min/max `mtime`/`atime` — useful to tell "this dir hasn't been
touched in 2 years" without a second scan.

For dirs, **subtree totals** (`logical_bytes`, `allocated_bytes`,
`file_count`, `dir_count`) cover everything beneath the dir. **Own totals**
(`own_logical_bytes`, `own_allocated_bytes`, `own_file_count`) cover only
files directly inside this dir, no descendants. The agent can compare the
two to tell "this dir has 5GB but only because of one subfolder" vs "this
dir itself holds 5GB of loose files". `largest_child_path` and
`largest_child_bytes` point to the immediate child that contributes most,
so an agent can navigate down a heavy branch in one hop.

`logical_bytes` is the apparent file size; `allocated_bytes` is what's actually
on disk (512 × blocks). They diverge for sparse files and for filesystems with
compression. **Ranked lists use allocated bytes for dirs and logical bytes for
files** — disk pressure correlates with allocated; file age/value correlates
with logical.

## Suggested agent follow-ups

After loading the JSON, an agent investigating disk pressure should:

1. **Confirm the symptom**: pick the volume in `volumes` with the highest
   `used_pct`. That's the target.
2. **Find the biggest tenants on that volume**: filter `top_directories` to
   paths under that mountpoint.
3. **Cross-reference with `categories`**: a 3 GB `node_modules` or a 1.5 GB
   `cache_go_build` is almost always safe to remove and rebuild. A 4 GB
   `vcs_git` may want `git gc --aggressive` rather than deletion.
4. **Check `stale_files`** for big regular files no one has read in months —
   archive candidates. Cross-check `owner_name` before proposing deletion.
5. **Check `recently_modified`** to find runaway logs or new build outputs
   that explain *why* the disk filled up *today*.
6. **Use `extensions`** to spot whole classes of waste (`.log`, `.gz`,
   `.dmp`, `.iso`, `.qcow2`).
7. **Inspect `large_sparse_files`** — a 50 GB qcow2 that's actually 2 GB on
   disk is fine; a 50 GB log that's 50 GB on disk is not.
8. **Pull the security lists** (`world_writable`, `setuid_setgid`) only if
   the user asked about security — they're noise during a cleanup task.

Before recommending any deletion, the agent should verify the path still
exists (`stat`) and re-check the size — the report is a static snapshot and
the user may have already cleaned up.

### Example agent queries (`jq`)

```sh
# Top 10 directories on the most-full volume
jq '.top_directories | .[0:10] | .[] | {path,allocated_bytes,categories}' report.json

# Total bytes in each waste category
jq '.categories | to_entries | map({cat: .key, bytes: (.value | map(.allocated_bytes) | add)})' report.json

# Stale files older than a year (sorted)
jq '.stale_files | map(select(.unused_days > 365)) | .[] | "\(.unused_days)d  \(.logical_bytes)  \(.path)"' report.json

# Per-user totals
jq '.owners | .[] | "\(.name)  \(.logical_bytes)  \(.file_count)"' report.json
```

## SECURITY

**This tool is strictly read-only.** It only calls `lstat`/`readdir`/`statfs` — it never opens, reads, modifies, moves, or deletes any file it scans. The only thing it writes is the JSON report you point `-out` at (or stdout). It does not follow symlinks and does not cross mount points by default, so it cannot be tricked into traversing outside the requested root.

## Dogfooding loop

The intended development workflow:

1. Run `diskscan` on a real machine that's tight on space.
2. Feed `report.json` to an agent: "what's eating disk; what's safe to remove."
3. Note where the agent had to guess or asked clarifying questions about the
   data — that's a missing field in the schema.
4. Add the field. Re-run. Repeat until the agent can complete the task with
   no extra `ls`/`du`/`stat` calls.

## Install as a Claude Code skill

diskscan ships as a Claude Code **skill** — the scanner binary, installer,
analysis prompt, and the full agent workflow bundled together so an agent can
drive the whole scan→recommend→cleanup loop. The packaged skill lives at
`dist/diskscan-skill.zip` (rebuilt by `./rebuild.sh`).

**One-liner (recommended):**

```sh
curl -fsSL https://raw.githubusercontent.com/ab0t-com/diskscan/main/install-skill.sh | bash
```

This downloads the skill zip and unpacks it to `~/.claude/skills/diskscan/`.
Start a new Claude Code session and ask it to scan your disk.

**Manual (same effect, nothing hidden):**

```sh
curl -fsSL https://raw.githubusercontent.com/ab0t-com/diskscan/main/dist/diskscan-skill.zip -o /tmp/diskscan-skill.zip
mkdir -p ~/.claude/skills
unzip -o /tmp/diskscan-skill.zip -d ~/.claude/skills   # -> ~/.claude/skills/diskscan/
```

A Claude Code skill is just a directory containing `SKILL.md` under
`~/.claude/skills/` (personal) or `.claude/skills/` (per-project). The zip
unpacks to exactly that layout; the bundled scanner stays executable. Use
`DEST=./.claude/skills bash install-skill.sh` to install it project-locally
instead, or `DISKSCAN_REF=<tag>` to pin a release.

> Both URLs read from `raw.githubusercontent.com`, so they work once
> `dist/diskscan-skill.zip` (and `install-skill.sh`) are committed and pushed to
> the `main` branch.
