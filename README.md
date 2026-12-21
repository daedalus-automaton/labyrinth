# labyrinth

A fully CLI-managed task manager backed by SQLite: create, track, grade, and close tasks with an explicit lifecycle state, backed by squash-aware git merge verification. Self-contained — depends only on git, SQLite, and the filesystem; strictly read-only against any git repo it inspects (it mutates only its own database).

## Data model

SQLite database (config `db_path`, default `~/.local/share/labyrinth/labyrinth.db`), schema created on first open:

```sql
CREATE TABLE IF NOT EXISTS projects (
  name      TEXT PRIMARY KEY,   -- repo-root basename
  repo_path TEXT NOT NULL DEFAULT ''  -- absolute repo root ('' = non-repo project)
);

CREATE TABLE IF NOT EXISTS tasks (
  id               INTEGER PRIMARY KEY,
  uuid             TEXT NOT NULL,             -- generated at insert; slug fallback for titles with no ASCII alphanumerics
  project          TEXT NOT NULL REFERENCES projects(name),
  slug             TEXT NOT NULL,             -- unique per project
  title            TEXT NOT NULL,
  brief            TEXT NOT NULL DEFAULT '',
  full_desc        TEXT NOT NULL DEFAULT '',
  status           TEXT NOT NULL DEFAULT 'filed',
  branch           TEXT,                      -- set by `attach`; grading input
  date_filed       INTEGER NOT NULL,          -- unix seconds
  changed_status_at INTEGER NOT NULL,          -- unix seconds, updated on every status change
  group_path       TEXT NOT NULL DEFAULT ''   -- group path; '' = ungrouped
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_tasks_project_slug ON tasks(project, slug);
```

- States: `filed` (created, no work), `started` (work picked up and begun, nothing branch-ready), `implemented` (work exists on a branch, unverified), `merged` (grading verified the work reached the target), `indexed` (closed), `deleted` (discarded — the row is retained for the audit trail), `deferred` (parked), `failed` (the latest implementation attempt did not land — retryable via a free transition back to `filed`/`started`).
- Timestamps are unix seconds internally, rendered local-timezone in all output.
- One database serves every project; every command operates on one project (repo-root basename, `-p <name>` override). `init` registers the project from the current repo root; `new` auto-registers when run inside a repo.

## Retention

- Open tasks (`filed`, `started`, `implemented`, `deferred`, `failed`) are never touched automatically — their `full_desc` is only ever cleared by an explicit `prune <task>…`.
- Closed tasks (`merged`, `indexed`, `deleted`) keep `full_desc` for 14 days after `changed_status_at`, then a lazy sweep (single idempotent `UPDATE` run on every invocation, before any output) trims `full_desc` to empty — the brief is kept permanently.
- The sweep only ever matches rows violating retention (closed + old + `full_desc` non-empty); a second run is a no-op.
- When the sweep trims anything it prints `pruned N task(s) past retention` to stderr (N > 0); silent otherwise.
- SQLite access: WAL journal + 5s busy_timeout — concurrent invocations never surface `database is locked`.

## Usage

```
labyrinth [-v | --version] [-h | --help]
labyrinth init
labyrinth new <title> --brief <text> --desc <text> [-p <project>] [--group <path>]
labyrinth list [-s <state>] [--json] [-p <project>] [--group <path>]
labyrinth projects [--json]
labyrinth show <task> [--json] [-p <project>]
labyrinth set <task> [--title <t>] [--brief <b>] [--group <path>] [-p <project>]
labyrinth edit <task> [-p <project>]
labyrinth state <task> <filed|started|implemented|merged|indexed|deleted|deferred|failed> [-p <project>]
labyrinth attach <task> <branch-ref> [-p <project>]
labyrinth defer <task> [-p <project>]
labyrinth delete <task> [-p <project>]
labyrinth index <task> [-p <project>]
labyrinth prune [<task>...] [-p <project>]
labyrinth branches [-p <project>]
labyrinth grade [task...] [-d | --default | -b | --branch <ref>] [--json] [-p <project>]
labyrinth completions <bash|zsh|fish>
labyrinth version
labyrinth help
```

- `-v`, `--version`, or the `version` subcommand print the version and exit; position-0 `-v` short-circuits before subcommand parsing.

- `init` registers the project from the current repo root (`git rev-parse --show-toplevel` → name + `repo_path`), idempotent.
- `new` inserts a row: title, `--brief`, and `--desc` are all required (missing → usage error); a uuid is generated at insert and stored in the `uuid` column; slug derived from the title (lowercase kebab-case, ASCII-only — non-ASCII dropped, spaces → `-`, runs collapsed, ≤ 64 chars), an empty derivation (title with no ASCII alphanumerics) falls back to the task's bare uuid; duplicate slug → hard error; `date_filed` = now, status `filed`; auto-registers the project from the current repo root when missing; `--desc` fills `full_desc`; `--group` sets `group_path` (default `''`, ungrouped).
- `list` prints a table: `ID␣│␣STATUS␣│␣GROUP␣│␣SLUG␣│␣CHANGED` (changed-status date), sorted by `changed_status_at` desc; `-s` filters by state; `-g`/`--group` filters by exact `group_path` match.
- `projects` prints a table: `PROJECT␣│␣OPEN␣│␣CLOSED` task counts.
- `show` prints all fields including `full_desc`.
- `set` updates title/brief/group in place (reslugs on title change, collision-checked); `--group -` clears the group.
- `edit` opens `full_desc` in `$EDITOR`; `$EDITOR` unset → clean error.
- `state` sets the status and stamps `changed_status_at`; any transition is legal (resurrecting a `deleted` task included); unknown state → usage error.
- `attach <task> <branch-ref>` binds any branch name: sets the `branch` column (ref must exist in the project's registered repo); not a status change, never stamps.
- `defer`, `delete`, `index` are status transitions (`deferred`, `deleted`, `indexed` respectively) stamping `changed_status_at`; `delete` never removes the row.
- `prune` with task refs trims `full_desc` on those tasks regardless of state (requested only); with no refs it runs the retention sweep manually.
- `branches` lists the project repo's local branches with their bound task, if any — unbound branches are the dangling work.
- `grade` verifies tasks in `filed`/`started`/`implemented` state that have a resolvable branch; closed states and `failed` are never re-graded. Git inspection runs against the project's registered repo, so `-p <project>` works from anywhere. On verified merge it sets `status = merged` and stamps `changed_status_at`. Unverifiable (pruned tip) tasks are reported and left untouched — never auto-merged.
- `--json` on `list`/`projects`/`show`/`grade` emits the same data as one JSON document — the machine face, kept in lockstep with the tables by goldens.
- `completions <bash|zsh|fish>` emits the completion script for that shell (source it in the shell rc); the hidden `__complete <shell> <args…>` subcommand is the internal protocol those scripts call back into and is not part of the public face. Both open the store read-only and skip the retention sweep.
- Task reference: id, slug, or unique slug prefix; ambiguity → error listing candidates.
- Project resolution, every command: `-p <name>` if given, else the repo-root basename of the current folder (`git rev-parse --show-toplevel`). Resolved and registered → the command operates on it; resolved but unregistered → error `unknown project: <name> — run labyrinth init in the repo, or pass -p <project>`; not a repo and no `-p` → error `no project: run labyrinth init inside a repo, or pass -p <project>`.
- `-p <project>` with an unregistered project errors as above; projects registered with `repo_path = ''` (non-repo) error `no repo registered for project: <name>` on `attach`/`branches`/`grade` — state commands work.
- Exit 0 on success, 1 on usage error, not-found, ambiguous reference, or grade failure. Errors prefixed `labyrinth:` on stderr.
- Tables are the default prose face: every column pads to the widest value actually shown in the result set, so all rows align and each stays one line — no wrapping or breaklines; width respects the terminal (ioctl when stdout is a tty, uncapped when piped), and only when a padded row still exceeds it does the widest flexible column truncate with `…`. `show` prints an aligned key/value block. Output shapes for `show`/`branches`/`grade` are proposed by the implementing round, recorded here when merged, and golden-pinned from day one; `list`'s and `projects`' shapes are fixed above.

## Grading

Branch resolution per task: the `branch` column only — set by `attach`, any branch name, resolved in the project's registered repo. No name conventions and no discovery heuristics: a task with no bound branch has nothing to grade and is reported as such. Binding is by ref name, so rebases are transparent: the tip resolves fresh at grade time, and verdicts are content-based (sha-agnostic) — a history rewrite cannot flip a verdict, and a stamped `merged` row is closed history that is never re-graded.

A squash merge lands the branch's work as a brand-new commit on the target with no ancestry link to the branch tip, so `git branch --no-merged` / merge-base checks cannot see it. Verdicts are therefore content-based:

1. `git merge-base --is-ancestor` fast path.
2. `git diff <base>...<tip> --name-only` → touched paths; per-path blob equality filters fork-point noise; empty set → merged.
3. Per divergent path: 3-way `git merge-file` reproduction (branch blob into base's current blob, fork point as base) reproducing the target blob exactly → absorbed; else blob-in-history walk via `git log --find-object=<blob> <base> -- <path>`.
4. File-name containment in squash commits is deliberately insufficient — a straggler path may ride a different merge.
5. Containment in any other local branch (`git branch --contains <tip>`, self skipped) counts as merged.
6. Verdicts memoized per tip sha, per invocation only. Grading is serial per task set — task stores are small; batching infra is deliberately absent until measured as slow.

Targets: default baseline `master`, integration `develop` falling back to baseline; `-d` auto-detects the default branch (`origin/HEAD` symref, else `master`, else `main`) as both; `-b <ref>` names both. `-d` and `-b` are mutually exclusive. Baselines hard-coded as above unless overridden by config or flags.

## Configuration

`~/.config/labyrinth/config.yaml` (yaml.v3): `db_path` (default `~/.local/share/labyrinth/labyrinth.db`), `baseline` (default `master`), `integration` (default `develop`). Missing file tolerated; defaults apply.

## Implementation layout

Private implementation under `internal/` (no public library API), binary entry `cmd/labyrinth/main.go` (`package main`, `os.Exit(cli.Main())`): `internal/cli` (subcommand dispatch, `version` var + `-v`/`version` short-circuit, exit codes; `args.go` flag parsing, `usage.go` help text, `commands.go` per-command implementations), `internal/config` (config load), `internal/store` (SQLite open + schema creation, project registry, task CRUD, status transitions with `changed_status_at` stamping, retention sweep, task-reference resolution; driver `modernc.org/sqlite` — pure Go, no cgo; WAL + busy_timeout), `internal/git` (plumbing: for-each-ref, contains, merge-base, diff, merge-file, find-object, rev-parse, repo-root detection), `internal/grade` (branch resolution, squash grading, memo map, task selection for grading), `internal/render` (pure renderers, table + JSON faces for list/show/projects/branches/grade output; `json.go`), `internal/complete` (completion scripts for bash/zsh/fish + the hidden `__complete` protocol, read-only store), `Makefile` (`build` ldflags-stamped, `install`, `test` -race), `*_test.go` (tempfile-DB fixtures, fixture git repos in `t.TempDir()`, golden CLI-output tests both faces, unit tests for slug derivation, transitions, retention-sweep boundaries and non-target protection, grading corners).

## Build & release

- Version wiring: `internal/cli` holds `var version = "(devel)"`; `make build` stamps it with the most recent git tag via `go build -ldflags "-X github.com/daedalus-garage/labyrinth/internal/cli.version=$$(git describe --tags --abbrev=0 2>/dev/null)"` — a plain `go build`/`go install` (no tags) reports `(devel)`.
- `make install` runs `go install ./cmd/labyrinth` from the repo root; releases are git tags (`vX.Y.Z`) — the next `make build`/`make install` picks the newest tag up.
- `make test` runs `go test -race -count=1 ./...` (uncached, race-true).
- `-v`/`version` output: the stamped version, or `(devel)`.

## Verification

`go build -o /dev/null ./...`, `go test ./...`, `go vet ./...`; golden tests pin every command's output.
