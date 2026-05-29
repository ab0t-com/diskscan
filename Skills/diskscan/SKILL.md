---
name: diskscan
description: >-
  Find and reclaim disk space on a Linux host by scanning a filesystem into a
  structured JSON report and turning it into a reviewed, typed cleanup plan.
  Bundles the diskscan binary, its installer, the analysis prompt, and the full
  agent workflow. Use when the user wants to free up disk space, find what is
  using a full or nearly-full disk, identify large/stale/forgotten files,
  surface safe-to-delete caches/build artifacts/Docker reclaimable space, audit
  a filesystem, or asks "what is eating my disk" / "what can I delete" / "my
  disk is full" / "df shows 95%". Also use to run a fresh diskscan, interpret an
  existing report.json, or drive the end-to-end scan→recommend→execute→verify
  cleanup loop.
---

# diskscan

`diskscan` walks one or more filesystem roots and emits a structured JSON
report built to be read by an agent: it ranks the biggest consumers, flags
stale data, buckets waste by category, and reports system signals (kernels,
journal, apt, snap, Docker). The loop this skill drives:

**scan → analyze → recommend → (approve) → execute → verify.**

Read-only by default. The scanner only `lstat`s files; this skill never deletes
anything without explicit per-action user approval.

## Hard safety rules (apply to every cleanup)

1. **Read-only until approved.** Propose commands; never run a mutating command
   (`rm`, `*prune`, `vacuum`, `gc`, `autoremove`, …) until the user approves
   that specific command.
2. **Never bundle high-risk actions.** Anything touching `backups`, Docker
   `local_volumes`, stale files of unknown owner, or paths under `/etc`,
   `/var/lib` databases, or home dirs outside known cache paths is presented
   individually with full rationale.
3. **Every action needs a dry-run sibling.** If no safe dry-run exists, mark the
   action `manual`.
4. **Sudo is opt-in.** State when a command needs `sudo`; never silently prepend it.
5. **Never recommend deleting what the report didn't show.** If a path isn't in
   the report, say so and suggest re-scanning that root.

## Step 1 — Get the scanner (just use the bundled binary)

The scanner ships **inside this skill** at `assets/diskscan` (Linux x86_64,
pure stdlib). Default to running it directly — no install, no network:

```sh
"<skill>/assets/diskscan" -h          # confirm it runs
```

If a writable local copy is easier, `cp "<skill>/assets/diskscan" ./diskscan &&
chmod +x ./diskscan`. That's all most cases need.

Optional installs (only if the user wants `diskscan` on their PATH, or isn't on
Linux x86_64):
- **Put it on PATH:** `bash "<skill>/scripts/install.sh"` → `~/.local/bin/diskscan`
  (HTTPS-only, SHA-256-verified, per-user; flags `--ref --prefix --dry-run
  --uninstall --force`). Needs network — it fetches the released binary.
- **Other arch / macOS:** the bundled binary won't run; rebuild the single
  stdlib file: `go build -o diskscan diskscan.go`.

## Step 2 — Scan

```sh
# Whole root device (full coverage needs root; sudo resets PATH, so use a path):
sudo "$(command -v diskscan || echo ./diskscan)" -root / -out report.json

# A single tree, smaller floor:
./diskscan -root "$HOME" -min-dir 256KB -out report.json
```

Behavior worth knowing:
- **Output:** with no `-out` on a terminal, writes `diskscan-report-<ts>.json`
  and prints the path; when piped it streams to stdout. `-out -` forces stdout.
- **Coverage:** symlinks are never followed; mount points aren't crossed unless
  `-cross-device`; pseudo-fs (`/proc`, `/sys`, `/snap`, …) are skipped unless
  `-include-pseudo`. Without sudo, root-owned dirs are permission-denied.
- **Tuning:** `-min-dir` (raise for big disks), `-stale-days`, `-top`,
  `-no-external` (skip docker/snap probes).
- Flags accept `-flag` or `--flag`; shortcuts: `-r -o -t -w -c -q`. Full help: `-h`.

After scanning, **read `coverage` first**: if `is_likely_incomplete` is true,
surface its `recommendation` (re-run with sudo / `-cross-device`) before
trusting the numbers.

## Step 3 — Analyze the report

Two ways to drive the analysis; pick by context:

- **Hand the report to a fresh agent.** Prepend `references/agent-prompt.md`
  (the verbatim analyst prompt) to `report.json`:
  ```sh
  { cat "<skill>/references/agent-prompt.md"; echo; echo '```json'; \
    cat report.json; echo '```'; } | <your-agent>
  ```
- **Analyze it directly here.** Follow the same read order:
  1. `volumes` → highest `used_pct` is the **target volume**; scope findings to it.
  2. `system` → outsized `journal_disk_usage_bytes` (>200 MB), `apt_archives_bytes`
     (>100 MB), non-in-use `boot_kernels`, `coredumps_bytes`.
  3. `docker` → deep analysis. Use the pre-computed hints (`dangling_images`,
     `unused_images`/`unused_image_bytes`, `stopped_container_bytes`,
     `idle_build_cache_bytes`) for the totals, then `image_detail` (rank by
     `unique_bytes`, target `dangling:true` or `containers:0`), `container_detail`
     (non-running, large `rw_bytes`), `volume_detail` (`links:0` = unused, but
     **review each — may be data**), `build_cache_detail` (`in_use:false`).
  4. `leaf_directories` → narrowest dirs explaining usage (NOT `top_directories`).
  5. `categories` → sum each bucket; focus on the biggest.
  6. `stale_files` → only if the user asks about archiving.

For exact field meanings, object shapes, and jq recipes, read
**`references/schema.md`**. For the complete typed, phase-by-phase automation
contract (risk/action tables, finding IDs, gap-reporting), read
**`references/AGENT_WORKFLOW.md`**.

## Step 4 — Recommend

Produce a terse plan (no preamble):

1. **Summary** — target volume, `used_pct`, free bytes; reclaimable in the safe
   tier and incl. low-risk.
2. **Findings table** — `id | kind | paths | bytes | risk | rationale`. `id` =
   stable hash of `kind + sorted_paths`; `risk` ∈ {safe, low, medium, high,
   dangerous}.
3. **Proposed actions**, ordered safest→riskiest, each with a dry-run, the
   execute command, sudo flag, and rollback hint.
4. **Manual-review items** — one paragraph each on why they aren't auto-recommended.

Default risk/action mappings (override with rationale):

| Category | Risk | Default action |
|---|---|---|
| `cache_*`, `build_artifact_*`, `vendored_deps` | safe / low | `rm -rf {path}` or the tool's clean cmd (`go clean -cache`, `npm`/`yarn cache clean`, `pip cache purge`) |
| `apt_archives` / `apt_lists` | safe | `sudo apt-get clean` |
| `journal` | low | `sudo journalctl --vacuum-size=200M` |
| `kernels` (not in use) | low | `sudo apt-get autoremove --purge` |
| `coredumps` / `crash_reports` | low | `sudo rm -rf /var/lib/systemd/coredump/*` |
| `docker` dangling images | safe | `docker image prune` |
| `docker` unused images (`containers:0`) | low | `docker image prune -a` (rank by `unique_bytes`) |
| `docker` stopped containers | low | `docker container prune` |
| `docker` idle build cache (`in_use:false`) | safe | `docker builder prune -f` |
| `docker` unused volumes (`links:0`) | **high** | per-volume review by `name` — may hold data |
| `vcs_git` | medium | `git -C {path} gc --aggressive --prune=now` (prefer over deletion) |
| `docker_volumes`, `backups`, unknown-owner `stale_file` | **high** | manual review only |

If `volumes[0].used_pct < 60`, the right answer is often "no action needed" —
say so and stop.

## Step 5 — Execute & verify (only after approval)

- Snapshot free space: `df -B1 --output=avail <mount> | tail -1`.
- Run each **dry-run** first; show output; then run the **execute** command only
  for actions the user approved. Log failures, don't abort the batch.
- Re-scan and diff `totals.allocated_bytes` before vs after to confirm the
  reclaim materialized; flag any finding whose path still exists at >50% of
  expected size.

`references/AGENT_WORKFLOW.md` specifies this loop (P0–P7) in full, including the
optional P7 "dogfood" step that feeds scanner gaps back into the tool.

## Bundled resources

- `assets/diskscan` — the scanner binary (Linux x86_64).
- `scripts/install.sh` — checksum-verifying installer / uninstaller.
- `references/agent-prompt.md` — verbatim analyst prompt to prepend to a report.
- `references/schema.md` — report JSON schema, field meanings, jq recipes.
- `references/AGENT_WORKFLOW.md` — full typed scan→cleanup→verify→improve playbook.
