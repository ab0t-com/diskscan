# diskscan — Agent Workflow

This document is the **automation contract** for agents driving the diskscan
self-improvement dogfood loop. Each phase has typed steps that an agent can
execute in order, with explicit inputs, outputs, preconditions, and exit
criteria. The intent is that an agent can run this loop end-to-end without
human input and produce both **cleanup recommendations** (the user-facing
output) and **scanner improvements** (the dogfood feedback).

## Top-level shape

```yaml
workflow: diskscan-dogfood
version: 1
phases:
  - { id: P0, name: PREPARE,      mode: read-only }
  - { id: P1, name: SCAN,         mode: read-only }
  - { id: P2, name: ANALYZE,      mode: read-only }
  - { id: P3, name: RECOMMEND,    mode: read-only,  produces: ACTION_PLAN }
  - { id: P4, name: CONFIRM,      mode: user-input, requires: ACTION_PLAN }
  - { id: P5, name: EXECUTE,      mode: mutating,   requires: user-approval }
  - { id: P6, name: VERIFY,       mode: read-only }
  - { id: P7, name: SELF_IMPROVE, mode: code-edit,  produces: scanner-diff }
exit_when: disk_free_pct_target_met OR no_more_safe_candidates
```

Phases P0–P3 and P6 are always safe (read-only). P4 is human-in-the-loop. P5
mutates the filesystem and must never run without explicit per-action
approval. P7 modifies `diskscan.go` based on what was missing in this run.

## Type definitions

```yaml
# Used by every step's `output` field so callers know what to consume.
types:
  Bytes:           uint64
  Path:            string
  ISO8601:         string
  Category:        enum [backups, cache_*, build_artifact_*, vcs_*, logs,
                         tmp_dir, trash, docker_*, snap_*, journal, apt_*,
                         kernels, coredumps, vendored_deps]
  RiskLevel:       enum [safe, low, medium, high, dangerous]
  Confidence:      enum [low, medium, high]
  ActionKind:      enum [delete, archive, compress, prune-cmd, rotate, manual]

  Finding:
    id:            string                # stable across runs
    kind:          Category
    paths:         [Path]
    bytes:         Bytes                 # estimated reclaimable
    last_used:     ISO8601 | null
    owner:         string
    rationale:     string                # 1-line WHY
    risk:          RiskLevel
    confidence:    Confidence

  ProposedAction:
    finding_id:    string
    action:        ActionKind
    command:       string                # exact shell command, no globs unless idempotent
    requires_sudo: bool
    dry_run_cmd:   string                # produces same listing without mutating
    rollback_hint: string                # what would restore the data, if anything
    risk:          RiskLevel

  GapReport:                             # P7 input
    missed_categories: [string]          # waste the agent saw but scanner didn't tag
    missing_fields:    [string]          # data the agent had to gather outside the report
    bad_heuristics:    [string]          # categories that fired on false positives
    perf_issues:       [string]
```

---

## P0 — PREPARE

**Goal**: confirm the tool exists, the working directory is writable, and the
target volume is identified.

```yaml
steps:
  - id: P0.1
    name: check-binary
    type: command
    cmd: test -x ./diskscan || go build -o diskscan diskscan.go
    on_fail: abort
    output: { binary_present: bool }

  - id: P0.2
    name: identify-target-volume
    type: command
    cmd: df -h --output=source,size,used,avail,pcent,target | sort -k5 -hr
    parse: pick the row with highest used%
    output: { target_mount: Path, used_pct: float, free_bytes: Bytes }

  - id: P0.3
    name: set-target
    type: decision
    if: P0.2.used_pct < 50
    then: { report: "disk healthy, no action needed", exit: true }
    else: continue
```

**Exit criterion**: a single `target_mount` selected (default `/`).

---

## P1 — SCAN

**Goal**: produce a fresh `report.json` for the target.

```yaml
steps:
  - id: P1.1
    name: scan-target
    type: command
    cmd: ./diskscan -root {{P0.2.target_mount}} -out report.json -min-dir 10MB
    timeout: 5m
    on_fail: retry once with -workers $((NPROC))
    output: { report_path: Path, duration_ms: int, error_count: int }

  - id: P1.2
    name: load-report
    type: read
    cmd: jq '.' report.json
    output: { report: Report }
```

**Defaults to tune**: `-min-dir` (raise for big disks to keep report compact),
`-stale-days` (lower if user explicitly cares about archive candidates).

**Exit criterion**: `report.json` exists with `volumes`, `leaf_directories`,
`categories`, `system`, `docker` populated (any may be empty arrays).

---

## P2 — ANALYZE

**Goal**: turn the report into a ranked, typed list of `Finding`s.

```yaml
steps:
  - id: P2.1
    name: rank-volumes
    input: report.volumes
    output: { hot_volume: Volume }                  # highest used_pct
    note: |
      All subsequent analysis is scoped to entries under hot_volume.mountpoint.

  - id: P2.2
    name: scan-leaf-directories
    input: report.leaf_directories
    rule: filter to paths under hot_volume.mountpoint, top 20 by allocated_bytes
    transform: each -> Finding(kind=auto, risk=auto, rationale=auto)
    output: { leaf_findings: [Finding] }

  - id: P2.3
    name: scan-categories
    input: report.categories
    for_each: cat, dirs
    transform:
      bytes:        sum(dirs[].allocated_bytes)
      risk:         lookup(cat)        # see RISK_TABLE below
      action:       lookup(cat)        # see ACTION_TABLE below
    output: { category_findings: [Finding] }

  - id: P2.4
    name: scan-system
    input: report.system
    extract:
      - if journal_disk_usage_bytes > 200MB: emit Finding(kind=journal, action=rotate)
      - if apt_archives_bytes > 100MB:       emit Finding(kind=apt_archives, action=prune-cmd)
      - if apt_lists_bytes > 200MB:          emit Finding(kind=apt_lists, action=prune-cmd)
      - for each boot_kernel where !in_use AND mtime < running.mtime:
                                              emit Finding(kind=kernels, action=prune-cmd)
      - if coredumps_bytes > 0:               emit Finding(kind=coredumps, action=delete)
      - if crash_reports_bytes > 50MB:        emit Finding(kind=crash_reports, action=delete)
    output: { system_findings: [Finding] }

  - id: P2.5
    name: scan-docker
    input: report.docker
    if: docker.available
    extract:
      # Prefer the deep detail + pre-computed hints over the summary buckets.
      - if dangling_images > 0:
            emit Finding(kind=docker_images_dangling,
                         bytes=sum(image_detail[dangling].unique_bytes),
                         action=prune-cmd, risk=safe,
                         rationale="untagged <none> layers; docker image prune")
      - if unused_images > 0:
            emit Finding(kind=docker_images_unused,
                         bytes=unused_image_bytes,     # ranked by unique_bytes
                         paths=image_detail[containers==0].(repository:tag),
                         action=prune-cmd, risk=low,
                         rationale="tagged but no container; docker image prune -a")
      - if stopped_container_bytes > 0:
            emit Finding(kind=docker_containers_stopped,
                         bytes=stopped_container_bytes,
                         paths=container_detail[state!=running].names,
                         action=prune-cmd, risk=low)
      - if idle_build_cache_bytes > 0:
            emit Finding(kind=docker_build_cache,
                         bytes=idle_build_cache_bytes,
                         action=prune-cmd, risk=safe)
      - for each volume_detail where links == 0:
            emit Finding(kind=docker_volume_unused,
                         bytes=volume.size_bytes, paths=[volume.name],
                         risk=high,        # may hold application data
                         action=manual)    # one finding per volume, never bundled
    output: { docker_findings: [Finding] }

  - id: P2.6
    name: scan-stale-files
    input: report.stale_files
    rule: top 20 by logical_bytes
    transform: each -> Finding(kind=stale_file, risk=medium, action=archive)
    output: { stale_findings: [Finding] }

  - id: P2.7
    name: merge-and-dedupe
    inputs: [leaf_findings, category_findings, system_findings,
             docker_findings, stale_findings]
    rule: |
      Drop a finding if any of its paths is inside another finding's path
      (the broader one wins) UNLESS the inner finding has a more specific
      action.
    output: { all_findings: [Finding] }
```

### RISK_TABLE (defaults; agent may override with rationale)

| Category | Risk | Why |
|---|---|---|
| `cache_*`, `build_artifact_*` | safe | rebuilds automatically |
| `apt_archives`, `apt_lists` | safe | refetched from network |
| `journal` | low | older logs are dropped; current logs retained |
| `kernels` (not-in-use) | low | re-installable from package manager |
| `coredumps`, `crash_reports` | low | diagnostic data, rarely re-read |
| `docker_images_dangling` | safe | untagged layers; docker re-pulls if needed |
| `docker_images_unused` | low | tagged but no container; re-pullable |
| `docker_containers_stopped` | low | writable layer of an exited container |
| `docker_build_cache` (idle) | safe | re-built on next build |
| `docker_volume_unused` | **high** | may hold application data; never auto-delete |
| `backups` | **high** | by definition irreplaceable |
| `vcs_git` | medium | `git gc` is safer than deletion |
| `stale_file` (no atime in >180d) | medium | might still be referenced |
| `vendored_deps` | low | `npm i` / `go mod vendor` regenerates |

### ACTION_TABLE

| Category | Default action |
|---|---|
| `cache_npm` | `rm -rf {path}` |
| `cache_pip` | `pip cache purge` |
| `cache_go_build` | `go clean -cache` |
| `cache_go_mod` | `go clean -modcache` |
| `cache_yarn` | `yarn cache clean` |
| `build_artifact_node` | `rm -rf {path}/node_modules` |
| `build_artifact_python` | `rm -rf {path}` |
| `journal` | `sudo journalctl --vacuum-size=200M` |
| `apt_archives` | `sudo apt-get clean` |
| `apt_lists` | `sudo apt-get clean && sudo apt-get update --no-download` |
| `kernels` | `sudo apt-get autoremove --purge` |
| `coredumps` | `sudo rm -rf /var/lib/systemd/coredump/*` |
| `docker_images_dangling` | `docker image prune` |
| `docker_images_unused` | `docker image prune -a` |
| `docker_containers_stopped` | `docker container prune` |
| `docker_build_cache` | `docker builder prune -f` |
| `docker_volume_unused` | manual review only (per volume, by name) |
| `vcs_git` | `git -C {path} gc --aggressive --prune=now` |

**Exit criterion**: `all_findings` is a typed list, each with id/kind/bytes/risk.

---

## P3 — RECOMMEND

**Goal**: convert `Finding`s into `ProposedAction`s the user can approve.

```yaml
steps:
  - id: P3.1
    name: order-by-impact
    input: all_findings
    rule: sort by (risk asc, bytes desc) — safest first, biggest within tier
    output: { ordered_findings: [Finding] }

  - id: P3.2
    name: build-actions
    for_each: finding
    rule: |
      Look up ACTION_TABLE[finding.kind]. Materialize {path} from
      finding.paths. Produce both command and dry_run_cmd. Include
      requires_sudo and rollback_hint.
    output: { actions: [ProposedAction] }

  - id: P3.3
    name: write-action-plan
    type: file
    path: ACTION_PLAN.md
    content: |
      ## Disk cleanup plan ({{timestamp}})
      Total reclaimable: {{sum(actions[].bytes)}}
      Disk currently {{used_pct}}% full → projected {{projected_pct}}%

      ### Safe tier (auto-approve candidate)
      ...
      ### Low risk
      ...
      ### Medium risk
      ...
      ### High risk — manual review
      ...
    output: { plan_path: Path }
```

**Exit criterion**: `ACTION_PLAN.md` written, every action has a `dry_run_cmd`.

---

## P4 — CONFIRM (human-in-the-loop)

**Goal**: present the plan and collect approvals.

```yaml
steps:
  - id: P4.1
    name: present-plan
    type: user-question
    prompt: |
      Reviewed {{N}} actions ({{total_bytes}} reclaimable).
      Approve which tiers?
    options: [safe-only, safe+low, safe+low+medium, custom, abort]
    output: { approved_tiers: [RiskLevel] }

  - id: P4.2
    name: per-action-approval-if-custom
    type: user-question
    when: approved_tiers contains "custom"
    for_each: action where action.risk in approved_tiers
    prompt: "Approve {{action.command}}? (y/n/skip)"
    output: { approved_actions: [ProposedAction] }
```

**Exit criterion**: `approved_actions` finalized (may be empty → exit
workflow).

**Hard rule**: **No action with `risk: high` or `dangerous` is ever included
in an "approve-all" bundle.** Each must be presented individually with full
rationale.

---

## P5 — EXECUTE

**Goal**: run approved actions, capture before/after metrics.

```yaml
steps:
  - id: P5.1
    name: snapshot-before
    type: command
    cmd: df -B1 --output=avail {{target_mount}} | tail -1
    output: { free_before: Bytes }

  - id: P5.2
    name: dry-run-each
    for_each: action
    type: command
    cmd: "{{action.dry_run_cmd}}"
    on_fail: skip action, log to ACTION_LOG.md
    output: { dry_run_outputs: [string] }

  - id: P5.3
    name: execute-each
    for_each: action
    type: command
    cmd: "{{action.command}}"
    capture: { stdout, stderr, exit_code, duration_ms }
    on_fail: log and continue (do NOT abort the batch)
    output: { execution_log: [ExecResult] }

  - id: P5.4
    name: snapshot-after
    type: command
    cmd: df -B1 --output=avail {{target_mount}} | tail -1
    output: { free_after: Bytes, reclaimed: Bytes (= free_after - free_before) }
```

**Exit criterion**: every approved action either succeeded or has a logged
failure. `reclaimed` recorded.

---

## P6 — VERIFY

**Goal**: re-scan and confirm expected savings actually materialized.

```yaml
steps:
  - id: P6.1
    name: rescan
    type: command
    cmd: ./diskscan -root {{target_mount}} -out report-after.json -min-dir 10MB
    output: { report_after: Report }

  - id: P6.2
    name: diff-totals
    inputs: [report_before, report_after]
    compute:
      bytes_recovered:  report_before.totals.allocated_bytes
                      - report_after.totals.allocated_bytes
      pct_recovered:    bytes_recovered / report_before.totals.allocated_bytes
    output: { delta: { ... } }

  - id: P6.3
    name: cross-check
    rule: |
      For each Finding we acted on, look it up by path in report_after.
      Flag any Finding where the dir/file still exists at >50% of expected
      size — the action did not work.
    output: { unexpected_residuals: [Finding] }
```

**Exit criterion**: `delta` written to `RESULT.md`; any residuals flagged.

---

## P7 — SELF_IMPROVE

**Goal**: feed back into scanner code. **This is the dogfood loop.**

```yaml
steps:
  - id: P7.1
    name: gather-gap-report
    type: introspection
    inputs:
      - all_findings from P2
      - execution_log from P5
      - unexpected_residuals from P6
    rule: |
      Build a GapReport listing:
        - Categories the agent had to *invent* (not in report.categories).
        - Fields the agent had to gather outside the report (e.g. shelled
          out to `du` or `ls -la` because the report lacked the data).
        - Categories whose dedup/heuristic over- or under-fired.
        - Probes that timed out or returned empty when data was present.
    output: { gap_report: GapReport }

  - id: P7.2
    name: propose-scanner-changes
    for_each: gap in gap_report
    rule: |
      Map each gap to a concrete diff in diskscan.go:
        - missing category → add to dirCategories or pathSubstringCategories
        - missing field → add to DirEntry/FileEntry/SystemInfo
        - bad heuristic → tighten the matcher or move to substring
        - perf issue → parallelize or skip
    output: { proposed_diffs: [Diff] }

  - id: P7.3
    name: apply-and-rebuild
    type: command
    cmd: |
      # Apply each diff, then verify the binary still compiles.
      go build -o diskscan diskscan.go
    on_fail: revert diff, log to FAILED_IMPROVEMENTS.md

  - id: P7.4
    name: regression-scan
    type: command
    cmd: ./diskscan -root /home/$USER -out report-regression.json -min-dir 10MB
    rule: confirm the new fields populate, no schema_version bump needed.
    output: { regression_ok: bool }

  - id: P7.5
    name: open-pr
    type: command (optional)
    cmd: |
      git add diskscan.go README.md
      git commit -m "diskscan: addresses gaps from {{run_id}}: {{summary}}"
    requires: git_repo
```

**Exit criterion**: either the scanner is improved and committed, or
`FAILED_IMPROVEMENTS.md` notes why a proposed change was rejected.

---

## Outer loop

```yaml
loop:
  while: NOT exit_condition
  body: [P0, P1, P2, P3, P4, P5, P6, P7]
exit_condition:
  any:
    - disk_free_pct >= target              # default 25%
    - len(P3.actions where risk in [safe,low]) == 0
    - human-abort
```

Run the loop up to N iterations (default 3). Each iteration starts with a
fresh scan, so improvements to the scanner from P7 of iteration *k* show up
in P1 of iteration *k+1*. That is the dogfood signal.

## Invariants (must always hold)

1. **Read-only by default.** P0–P3, P6, P7.1–P7.2, P7.4 never mutate disk
   contents.
2. **No auto-execution of high-risk actions.** Anything that touches
   user data, backups, or docker volumes requires per-action explicit
   approval.
3. **Every command has a dry-run sibling.** If you cannot produce one,
   the action is `manual`.
4. **Sudo is opt-in.** Never invoke `sudo` without it being declared in
   the `ProposedAction.requires_sudo` field and shown to the user.
5. **Findings are stable across runs.** A finding's `id` is `sha256(kind +
   sorted_paths)` so an agent can correlate "this is the same finding I
   saw last run".
6. **Scanner improvements are reversible.** P7 always commits to a branch
   or stashes the diff so a bad scanner update can be rolled back.

## Failure handling

| Failure | Reaction |
|---|---|
| P1 scan timeout | retry with `-workers $((NPROC))` and `-min-dir` bumped 10× |
| P1 produces 0 bytes total | abort; the binary is probably broken |
| P5 action exits non-zero | log, continue with next action |
| P5 action reclaims < 10% of expected | flag for P7 (heuristic over-estimated) |
| P6 diff shows growth | something else wrote to disk during the run; re-scan and continue |
| P7 build fails | revert the proposed diff, log to FAILED_IMPROVEMENTS.md |

## Files the workflow produces

- `report.json` — scanner output (input to P2)
- `ACTION_PLAN.md` — human-readable plan (output of P3)
- `ACTION_LOG.md` — per-action execution log (output of P5)
- `report-after.json` — post-execution scan (output of P6)
- `RESULT.md` — before/after delta (output of P6)
- `GAP_REPORT.md` — what the scanner missed (output of P7.1)
- `FAILED_IMPROVEMENTS.md` — scanner changes that didn't compile/regress
