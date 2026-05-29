# diskscan report schema (v1.0)

The report is a single JSON object. Read fields in this order of usefulness
for "find the waste": `coverage` → `volumes` → `leaf_directories` →
`categories` → `system` → `docker`.

## Table of contents
- [Top-level fields](#top-level-fields)
- [coverage — read this first](#coverage--read-this-first)
- [Ranked directory lists](#ranked-directory-lists)
- [Ranked file lists](#ranked-file-lists)
- [categories](#categories)
- [system](#system)
- [docker](#docker)
- [Object shapes](#object-shapes)
- [jq recipes](#jq-recipes)

## Top-level fields

| Field | What's in it |
|---|---|
| `schema_version` | `"1.0"`. |
| `generated_at` / `duration_ms` / `host` / `roots` / `flags` | Run metadata; `flags` records the CLI flags used. |
| `coverage` | **Read first.** What was and wasn't scanned. |
| `volumes` | Per-filesystem total/free/used. Pick the highest `used_pct` as the target. |
| `totals` | Aggregate logical vs allocated bytes, file/dir/symlink counts. |
| `top_directories` | Dirs ranked by allocated bytes; **includes nested parents**. |
| `leaf_directories` | Same ranking, passthrough parents removed. **Start here.** |
| `top_files` | Files ranked by logical size. |
| `stale_files` | Big files (≥1 MB) with `atime` older than `-stale-days`. |
| `oldest_files` | Files by mtime ascending. |
| `recently_modified` | Big files modified within `-recent-days` — explains *new* growth. |
| `categories` | Waste-category → ranked dir list. |
| `owners` / `extensions` | uid → bytes/files; extension → bytes/files. |
| `world_writable` / `setuid_setgid` / `broken_symlinks` / `large_sparse_files` | Security/oddity surfaces. Skip during cleanup unless asked. |
| `errors` / `counters` | Capped scan errors; walked/skipped/error counts. |
| `hardlink_savings_bytes` | Bytes that would have been double-counted across hardlinks. |
| `system` | Non-walk signals: kernels, swap, journal, apt, snap, unscanned mounts, block devices, coredumps. |
| `docker` | `docker system df` parsed; absent if docker missing or `-no-external`. |

## coverage — read this first

```
coverage: {
  walked_bytes, permission_denied_dirs[], permission_denied_count,
  unscanned_mount_bytes, unscanned_mount_count, skipped_pseudo_fs_count,
  ran_as_uid, ran_as_root, is_likely_incomplete, recommendation?
}
```

If `is_likely_incomplete` is true, the scan missed material data — surface
`recommendation` (usually "re-run with sudo" or "pass -cross-device") before
trusting totals. A non-root run silently drops `/root`, `/var/lib/*`, `/opt/*`.

## Ranked directory lists

`top_directories` contains nested parents (`/a`, `/a/b`, `/a/b/c` may all
appear). `leaf_directories` filters out "passthrough" parents whose size is
≥90% explained by a single child, giving the narrowest dir that actually
explains the usage. **Analyze `leaf_directories`, not `top_directories`.**

## Ranked file lists

Ranked lists use **allocated** bytes for dirs and **logical** bytes for files
(disk pressure ∝ allocated; file value/age ∝ logical). `stale_files` is the
prime archive/delete pool; cross-check `owner_name` before proposing deletion.

## categories

`categories` is a map of category key → `DirEntry[]`, deduped at the topmost
matching ancestor. Known keys include: `backups`, `cache_generic`,
`cache_npm`, `cache_pip`, `cache_go_build`, `cache_go_mod`, `cache_yarn`,
`cache_system`, `build_artifact_node`, `build_artifact_python`,
`build_artifact_generic`, `build_artifact_rust_or_java`, `build_artifact_next`,
`build_artifact_nuxt`, `build_cache_gradle`, `build_cache_maven`,
`build_cache_cargo`, `vendored_deps`, `logs`, `tmp_dir`, `trash`, `vcs_git`,
`vcs_hg`, `vcs_svn`, `docker_state`, `container_state`, `crash_reports`.

## system

```
system: {
  kernel_release?, kernel_modules_bytes, journal_disk_usage_bytes,
  apt_archives_bytes, apt_lists_bytes, snap_mounts_bytes, coredumps_bytes,
  crash_reports_bytes, swap_files?[], boot_kernels?[], snap_packages?[],
  unscanned_mounts?: Volume[], block_devices?[], probe_errors?[]
}
```

Numeric byte fields are always present (0 means "probed, found nothing").
`boot_kernels[].in_use` matches the running kernel; non-in-use older kernels
are autoremove candidates.

## docker

Deep Docker analysis lives here. Two layers: aggregate buckets (the summary)
and per-object detail (the deep pass from `docker system df -v`).

```
docker?: {
  available, error?,
  images, containers, local_volumes, build_cache,   // each: {total, active, size_bytes, reclaimable_bytes}
  total_size_bytes, total_reclaimable_bytes,

  // Per-object detail, each sorted largest-first (absent if verbose probe failed):
  image_detail?:       [{ id, repository, tag, created_since?, size_bytes,
                          shared_bytes, unique_bytes, containers, dangling }],
  container_detail?:   [{ id, names, image, state, status?, rw_bytes,
                          virtual_bytes, local_volumes, created_since? }],
  volume_detail?:      [{ name, driver?, mountpoint?, links, size_bytes }],
  build_cache_detail?: [{ id, cache_type?, size_bytes, in_use, shared,
                          usage_count, last_used_since? }],

  // Pre-computed safe-prune hints (*_bytes = disk reclaimed by that prune):
  dangling_images, unused_images, unused_image_bytes,
  stopped_containers, stopped_container_bytes,
  unused_volumes, unused_volume_bytes,   // REVIEW each — a volume may hold data
  idle_build_cache_bytes
}
```

How to use the deep fields:

- **`image_detail`** — `dangling:true` (untagged) or `containers:0` (tagged but
  unused) images are prune candidates. Rank by **`unique_bytes`** (what's
  actually freed by removing that image), NOT `size_bytes` (which counts shared
  layers you won't reclaim).
- **`container_detail`** — non-`running` containers with large `rw_bytes` are
  `docker container prune` candidates; `rw_bytes` is exactly what `rm` frees.
- **`volume_detail`** — `links:0` means no container references it. Often the
  biggest hidden win, but a stopped DB's data volume also shows `links:0` —
  **always present volume deletion for individual review**, keyed by `name`.
- **`build_cache_detail`** — `in_use:false` entries are reclaimable via
  `docker builder prune`; `idle_build_cache_bytes` is the total.

Safe wins: `dangling_images`, `unused_images` (by `unique_bytes`),
`idle_build_cache_bytes`. **Never** auto-recommend volume deletion —
`local_volumes` / `volume_detail` is application data.

```sh
# Images safe to prune, by bytes actually freed
jq '.docker.image_detail | map(select(.dangling or .containers==0))
    | sort_by(-.unique_bytes) | .[] | {repository,tag,unique_bytes,dangling}' report.json
# Unused volumes (review each before deleting)
jq '.docker.volume_detail | map(select(.links==0)) | .[] | {name,size_bytes}' report.json
```

## Object shapes

**Volume**: `mountpoint, device, fstype, total_bytes, free_bytes, used_bytes,
used_pct, inodes_total, inodes_free, read_only`.

**DirEntry**: `path`; subtree totals `logical_bytes, allocated_bytes,
file_count, dir_count`; own-only totals `own_logical_bytes,
own_allocated_bytes, own_file_count`; `largest_child_path/_bytes` (navigate
down a heavy branch in one hop); `depth, owner_uid, owner_name, group_gid,
group_name, mode, mtime`; subtree `newest_mtime/oldest_mtime/newest_atime`;
`categories[]`.

Compare subtree vs own totals to tell "heavy because of one child" from "heavy
itself".

**FileEntry**: `path, logical_bytes, allocated_bytes, owner_uid/name,
group_gid/name, mode, mtime, atime, ctime, age_days, unused_days, ext?,
category?, hardlink_count?, hardlink_dedup?`. `hardlink_dedup` is true on every
occurrence except the first — deleting one path frees nothing until the last
link goes.

## jq recipes

```sh
# Target volume (highest used%)
jq '.volumes | max_by(.used_pct) | {mountpoint,used_pct,free_bytes}' report.json

# Top 10 leaf dirs
jq '.leaf_directories[0:10] | .[] | {path,allocated_bytes,categories}' report.json

# Bytes per waste category
jq '.categories | to_entries | map({cat:.key, bytes:(.value|map(.allocated_bytes)|add)}) | sort_by(-.bytes)' report.json

# Stale files unused > 1 year
jq '.stale_files | map(select(.unused_days>365)) | .[] | "\(.unused_days)d  \(.logical_bytes)  \(.path)"' report.json
```
