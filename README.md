# labyrinth

Cross-references a project's daedalus runs against its task files and local git branches, and grades each task file / issue-branch by whether its work reached the merge target — squash-merge-aware, because plain `git branch --no-merged` cannot see squash merges. Strictly read-only against the repo: it never mutates git state or files. Consumers that parse the output (`tasks-cleanup`, `daed-cont`, `run-daedalus` skill docs, ai-memory notes) are updated in the same change.

## Dependency

Labyrinth is an independent project; daedalus is consumed only through its external contracts — the Temporal visibility attributes, the `daedalus: issue …` / close-commit subjects, and its config `temporal.host`. Run memory comes from the visibility attributes (`DaedalusTaskFile`, `DaedalusRepo`), which daedalus must expose first (tracked in daedalus's own task tracker). Until then the plain and match views are dead — labyrinth parses no shell history, ever.

## Usage

```
labyrinth [match] [branch] [--all] [-d | --default | -b | --branch <ref>]
```

- plain view: every run in Temporal visibility for the current repo, newest first; errors `labyrinth: no runs found for project: <name>` (exit 1) on zero rows.
- `match`: one graded line per task file. Anchors on current files (mtime ≤ 30d, top-level `done-index.md` excluded) plus gone files whose newest run is ≤ 30d old (` (file gone)` marker). Older files appear under a `stale (not graded, >30d)` heading with their last-run stamp — never silently dropped.
- `branch`: dangling local issue-branches plus last-run mapping.
- `--all`: opt-in full-history grading, no 30d window.
- `-d, --default`: grade against the auto-detected default branch (`origin/HEAD` symref, else `master`, else `main`) as both baseline and integration target.
- `-b, --branch <ref>`: grade against the named ref as both baseline and integration target. Mutually exclusive with `-d`. Without either: baseline `master`, integration `develop` falling back to `master`.
- Unknown args → usage error, exit 1; all errors prefixed `labyrinth:` on stderr; exit 1 on unknown arg, unreachable Temporal frontend, zero runs in plain view, missing task dir.
- `match` + `branch` combine into one report: `branches:` header, blank line, `task files:`, match section.

Project identity: repo root via `git rev-parse --show-toplevel`; visibility scoped by `DaedalusRepo == <repo root>` verbatim.

## Configuration

Global only: `~/.config/labyrinth/config.yaml` (`temporal.host`, `temporal.namespace`) with per-key fallback to `~/.config/daedalus/config.yaml` (`temporal.host`); defaults `127.0.0.1:7233` / `default`; parsed with yaml.v3. No queue key — repo scoping makes it redundant, and per-project queues (some projects set their own) never leak in.

## Data sources

1. Temporal visibility: one `ListWorkflow` query with the `DaedalusRepo` filter. Per row: workflow id (displayed verbatim, never decomposed), `DaedalusStatus`, `DaedalusStartedAt` (ran-at instant; row StartTime is submission), `LastActivityAt`, close time, `DaedalusDependsOn`, `DaedalusTaskFile` (verbatim `-task/--task` value), `DaedalusRepo`. Rows predating the attributes carry no task-file link → stamped `link unknown`; no convention inference (issue names are operator-typed and ambiguous — e.g. one issue name substring-matched two different files in real history).
2. Live local branches — one `for-each-ref --format='%(refname:short)%09%(objectname)'` call.
3. Reflogs — deleted branches via `$GITDIR/logs/refs/heads/<branch>`, tip = last entry's new sha.
4. git-del logs — `~/.cache/git-del/*.log`, `branch<TAB>sha`, last record per branch wins, sha must match `^[0-9a-f]{7,}$`; format stays git-del-owned.
5. Delivery commits on the current branch — subject `daedalus: issue <name>`; committer date outranks all branch-suffix epochs.
6. Close commits on aborted snapshots — `daedalus: workflow <id> closed without approval` (legacy `daedalus: run closed without approval`); the close commit's wid replaces the row's wid on the aborted path.
7. Task files — `~/Projects/tasks/<project>/**/*.md`, exact top-level `done-index.md` excluded.
8. Grading baselines — per the flag matrix above.

Branch shapes match the core name, not the prefix: `issue-<name>` with optional numeric `-<epoch>` or `-YYYYMMDD-HHMM` delivery-rename suffix under any one-level prefix, live or reflog; aborted `aborted/[<flow>-]issue-<name>`. `branch_prefix` is deployment config and never matched literally.

Name resolution: workflow ids are never parsed. A run's issue name is the longest `<name>` with a candidate artifact for `issue-<name>` (live/reflog/git-del) whose wid ends with `-<name>`; the branch view mirrors it; the delivery grep uses the same name. Accepted corners, both report-visible and never a false `[merged]`: a wid whose true-name artifacts are all gone may resolve to a shorter suffix name; a run whose only record is a delivery commit with zero branch artifacts is missed.

## Status ladder (match view)

- `[task-filed]` — file exists, no run ever linked (`link unknown` rows do not count as links).
- `[daedalus-ran]` — runs linked, no branch anywhere for the newest run, no qualifying aborted snapshot. Stamp `↳ <YYYYMMDD-HHMM> <wid> (ran, no branch)`.
- `[waiting-merge]` — branch found, work not in the grading target, not contained in another local branch. Stamp `↳ <YYYYMMDD-HHMM> <wid>: <branch>`.
- `[merged]` — work landed: current checked-out branch (unconditional), tip contained in another local branch, ancestor of baseline, squash-absorbed, contained in the integration ref, or aborted snapshot postdating the newest run / verifiably absorbed. Stamp `↳ <YYYYMMDD-HHMM> <wid>: <branch>`; empty date when the tip object is pruned.
- Pruned tip whose grading is unverifiable grades `[waiting-merge]` with `↳ <wid>: <branch> (tip pruned)` — never a silent `[merged]`.

Branch view statuses: `merged` (is the current branch) else `unfinished`.

## Squash-aware grading

1. `git merge-base --is-ancestor` fast path.
2. `git diff <base>...<tip> --name-only` → touched paths; per-path blob equality filters fork-point noise; empty set → merged.
3. Per divergent path: 3-way `git merge-file` reproduction (branch blob into base's current blob, fork point as base) reproducing the target blob exactly → absorbed; else blob-in-history walk via `git log --find-object=<blob> <base> -- <path>`.
4. File-name containment in squash commits is deliberately insufficient — a straggler path may ride a different merge.
5. Containment in any other local branch (`git branch --contains <tip>`, self skipped) counts as merged / not dangling.
6. Verdicts memoized per tip sha, per invocation only.

## Output contract

- Runs view: `<YYYY-MM-DD HH:MM>␣␣<name padded to 24>␣<file>` (file column = `DaedalusTaskFile`; `link unknown` marker in its place on pre-attr rows), newest first by `DaedalusStartedAt`.
- Match view: `[status]␣␣<relpath>[ (file gone)]`.
- Stamps: `    ↳ <YYYYMMDD-HHMM> <wid>: <branch>`, `    ↳ <YYYYMMDD-HHMM> <wid>: <branch> (tip pruned)`, `    ↳ <YYYYMMDD-HHMM> <wid> (ran, no branch)`, `    ↳ <wid>: <branch>` (merged, pruned tip — no date), `    ↳ dep <workflow-id>`, `    ↳ link unknown`.
- Branch view: `<YYYY-MM-DD HH:MM>␣␣<branch> (<status>)` then `    ↳ <name> → <file> (last run <YYYY-MM-DD HH:MM>)` or `    ↳ no daedalus run found in history`.
- Stale section: `stale (not graded, >30d)` heading, then `[stale]␣␣<relpath>` with `    ↳ last run <YYYY-MM-DD HH:MM>`.
- Default-mode lines are byte-compatible with the report format downstream automation already parses; local-timezone dates; Unix-seconds epochs internally.

## Performance

- Grade only what the active view consumes; match view grades tips reachable from its files' newest runs.
- Batched git: one `for-each-ref` for all tips, `cat-file --batch` for blob reads, `for-each-ref --merged <tip>` for containment, `--find-object` for absorption.
- Goroutine pool (min(GOMAXPROCS, work)) over per-tip grading; git is shelled out — go-git lacks `merge-file` and is slow at log walks.
- Grading-result persistence across invocations: deliberately deferred until per-run latency still matters after batching.

## Implementation layout

Single flat Go package, binary `labyrinth`, module root = repo root: `main.go` (args, routing, exit codes), `config.go` (config chain), `visibility.go` (Temporal client `go.temporal.io/api`, typed row structs), `git.go` (batched plumbing + name-set enumeration), `grade.go` (candidates, suffix resolution, squash grading, memo map, pool), `report.go` (pure renderers), `*_test.go` (fixture repos in `t.TempDir()` incl. GC'd-tip simulation via fake git-del log + missing object, golden-file output tests, unit tests for suffix resolution / candidate ranking / config chain).

Consumer migration lands with the binary: the consuming skill docs re-point to `labyrinth` with the new flag surface.

## Verification

`go build -o /dev/null ./...`, `go test ./...`, then one live pass per view (`labyrinth`, `labyrinth match`, `labyrinth branch`, `labyrinth match -d`, `labyrinth match -b develop`) against a real project once the daedalus attributes have landed.
