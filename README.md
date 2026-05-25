# diskscan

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

| Flag | Default | Meaning |
|---|---|---|
| `-root` | `/` | Scan root. Repeatable. |
| `-out` | stdout | JSON output path. |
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
| `docker` | Output of `docker system df` parsed into structured form (images / containers / volumes / build cache, with total + reclaimable bytes). Absent if `docker` is not in PATH or the daemon is unreachable. Suppress with `-no-external`. |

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
