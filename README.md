# labyrinth

[![CI](https://github.com/daedalus-automaton/larbyrinth/actions/workflows/ci.yml/badge.svg)](https://github.com/daedalus-automaton/larbyrinth/actions/workflows/ci.yml) [![Coverage](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/daedalus-automaton/larbyrinth/badges/badges/coverage.json)](https://github.com/daedalus-automaton/larbyrinth/tree/badges) [![Release](https://img.shields.io/github/v/release/daedalus-automaton/larbyrinth)](https://github.com/daedalus-automaton/larbyrinth/releases) [![Go version](https://img.shields.io/github/go-mod/go-version/daedalus-automaton/larbyrinth)](https://github.com/daedalus-automaton/larbyrinth/blob/thread/go.mod)

A fully CLI-managed task manager: create, track, grade, and close tasks with an explicit lifecycle state, backed by squash-aware git merge verification. Self-contained — depends only on git and the filesystem; strictly read-only against any git repo it inspects (it mutates only its own local store).

## Data model

Tasks live in one local store (config `db_path`, default `~/.local/share/labyrinth/labyrinth.db`), created on first open. Each task carries: `id`, `uuid` (generated at creation), `project`, `slug` (unique per project), `title`, `brief`, `full_desc`, `status`, `branch` (set by `attach`; grading input), `commit_hash` (set by `attach --commit`; grading fallback evidence when the branch dangles), `date_filed` (unix seconds), `changed_status_at` (unix seconds, updated on every status change), `effort` (free-form level: built-ins `low`, `medium`, `high`, custom values stored verbatim; unset/empty reads as `low`), and `priority` (mirrors `effort`: free-form level, built-ins `low`/`medium`/`high`, custom values stored verbatim, unset/empty reads as `low`).

- States: `filed` (created, no work), `started` (work picked up and begun, nothing branch-ready), `implemented` (work exists on a branch, unverified), `merged` (grading verified the work reached the target), `indexed` (closed), `deleted` (discarded — the task is retained for the audit trail), `deferred` (parked), `failed` (the latest implementation attempt did not land — retryable via a free transition back to `filed`/`started`), `undefined` (filed but not execution-ready — has open questions).
- Timestamps are unix seconds internally, rendered local-timezone in all output.
- One store serves every project; every command operates on one project (repo-root basename, `-p <name>` override). `init` registers the project from the current repo root; `new` auto-registers when run inside a repo.

## Retention

- Open tasks (`filed`, `started`, `implemented`, `deferred`, `failed`, `undefined`) are never touched automatically — their `full_desc` is only ever cleared by an explicit `prune <task>…`.
- Closed tasks (`merged`, `indexed`, `deleted`) keep `full_desc` for 14 days after `changed_status_at`, then a lazy sweep (a single idempotent pass run on every invocation, before any output) trims `full_desc` to empty — the brief is kept permanently.
- The sweep only ever matches tasks violating retention (closed + old + `full_desc` non-empty); a second run is a no-op.
- When the sweep trims anything it prints `pruned N task(s) past retention` to stderr (N > 0); silent otherwise.
- Concurrent invocations never surface lock errors — store access is serialized internally.

## Usage

### Commands

| Command | Description |
|---|---|
| `labyrinth [-v \| --version] [-h \| --help]` | global banner: `-v`/`--version` and `-h`/`--help` short-circuit before subcommand parsing (see the `version` and `help` rows). |
| `labyrinth init` | registers the project from the current repo root (`git rev-parse --show-toplevel` → name + `repo_path`), idempotent. |
| `labyrinth new <title> --brief <text> --desc <text> [-p <project>] [--effort <level>] [--priority <level>]` | creates a task: title, `--brief`, and `--desc` are all required (missing → usage error); a uuid is generated at creation and stored with the task; slug derived from the title (lowercase kebab-case, ASCII-only — non-ASCII dropped, spaces → `-`, runs collapsed, ≤ 64 chars), an empty derivation (title with no ASCII alphanumerics) falls back to the task's bare uuid; duplicate slug → hard error; `date_filed` = now, status `filed`; auto-registers the project from the current repo root when missing; `--desc` fills `full_desc`; `--effort` sets the effort level (built-ins `low`, `medium`, `high`, custom values stored verbatim; default unset → `low`); `--priority` sets the priority on the same terms. |
| `labyrinth list [-s <state>] [-S <column>] [--desc] [-b \| --branches] [-a \| --all] [-h \| --hide <status>...] [--json] [-p <project>]` | prints a table: `ID␣│␣STATUS␣│␣EFFORT␣│␣PRIORITY␣│␣SLUG␣│␣CHANGED` (changed-status date), sorted by status rank then `changed_status_at` asc; `-S`/`--sort <column>` orders by one column instead (`id`, `status`, `effort`, `priority`, `slug`, `changed`; unknown column → usage error), ascending by default with `id` breaking ties, `--desc` inverting to descending (`effort`, `priority`, and `status` sort as stored text — `status` alphabetically, not by the rank order used by default); `--desc` without `-S` is ignored and the default order applies. `indexed` and `deleted` tasks are hidden by default (closed bookkeeping): `-a`/`--all` reveals them, and `-h`/`--hide <status>` adds statuses to the hidden set (repeatable, comma-separated values accepted; unknown status is a usage error naming the valid states); an explicit `-s` state filter always wins over both (`-s deleted` shows them). `-b`/`--branches` appends `BRANCH` and `COMMIT` columns after `CHANGED` (commit in 7-char short form, `-` when unset). `--json` follows the same visibility and column rules. |
| `labyrinth projects [--json]` | prints a table: `PROJECT␣│␣OPEN␣│␣CLOSED` task counts. |
| `labyrinth show <task> [--json] [-p <project>]` | prints all fields including `full_desc`. |
| `labyrinth set <task> [--title <t>] [--brief <b>] [--effort <level>] [--priority <level>] [-p <project>]` | updates title/brief/effort/priority in place (reslugs on title change, collision-checked); `--effort -` resets the effort to `low`; `--priority -` resets the priority likewise. |
| `labyrinth edit <task> [-p <project>]` | opens `full_desc` in `$EDITOR`; `$EDITOR` unset → clean error. |
| `labyrinth state <task> <filed\|started\|implemented\|merged\|indexed\|deleted\|deferred\|failed\|undefined> [-p <project>]` | sets the status and stamps `changed_status_at`; any transition is legal (resurrecting a `deleted` task included); unknown state → usage error. |
| `labyrinth attach <task> <branch-ref> [--commit <hash>] [-p <project>]` | binds any branch name: sets the task's `branch` (ref must exist in the project's registered repo); `--commit` stores the hash verbatim (trimmed) alongside the branch, and omitting it leaves any stored hash unchanged; not a status change, never stamps. |
| `labyrinth defer <task> [-p <project>]` | status transition to `deferred`, stamping `changed_status_at`. |
| `labyrinth delete <task> [-p <project>]` | status transition to `deleted`, stamping `changed_status_at`; never removes the task. |
| `labyrinth index <task> [-p <project>]` | status transition to `indexed`, stamping `changed_status_at`. |
| `labyrinth prune [<task>...] [-p <project>]` | with task refs, trims `full_desc` on those tasks regardless of state (requested only); with no refs, runs the retention sweep manually. |
| `labyrinth branches [-p <project>]` | lists the project repo's local branches with their bound task, if any — unbound branches are the dangling work. |
| `labyrinth grade [task...] [-d \| --default \| -b \| --branch <ref>] [--json] [-p <project>]` | verifies tasks in `filed`/`started`/`implemented` state that have a resolvable branch or a stored commit hash; closed states and `failed` are never re-graded. Git inspection runs against the project's registered repo, so `-p <project>` works from anywhere. On verified merge it sets `status = merged` and stamps `changed_status_at`. When the bound branch does not resolve (dangling, swept, renamed) and a `commit_hash` is stored, the hash is the merge evidence: the commit must exist in the repo and be reachable from the repo's default branch; an unknown hash reports not-verified and leaves the task untouched — never auto-merged. Squash landings (the original commit unreachable) stay unverifiable by hash. `-d` auto-detects the default branch as both targets; `-b` names both; mutually exclusive. |
| `labyrinth completions <bash\|zsh\|fish>` | emits the completion script for that shell. The hidden `__complete <shell> <args…>` protocol opens the store read-only and skips the retention sweep. |
| `labyrinth completions install [bash\|zsh\|fish]` | installs completion for the current user; if no shell is specified, uses `$SHELL`. |
| `labyrinth version` | prints the version and exits; `-v`/`--version` also work — a position-0 `-v` short-circuits before subcommand parsing. |
| `labyrinth help` | prints the help text; `-h`/`--help` also work. |

### Behavior

| Topic | Rule |
|---|---|
| Task reference | id, slug, or unique slug prefix; ambiguity → error listing candidates. |
| Project resolution | `-p <name>` if given, else the repo-root basename of the current folder (`git rev-parse --show-toplevel`). Resolved and registered → the command operates on it; resolved but unregistered → error `unknown project: <name> — run labyrinth init in the repo, or pass -p <project>`; not a repo and no `-p` → error `no project: run labyrinth init inside a repo, or pass -p <project>`. |
| Non-repo projects | projects registered without a repo error `no repo registered for project: <name>` on `attach`/`branches`/`grade` — state commands work. |
| JSON face | `--json` on `list`/`projects`/`show`/`grade` emits the same data as one JSON document — the machine face, kept in lockstep with the tables. |
| Table face | tables are the default prose face: every column pads to the widest value actually shown in the result set, so all rows align and each stays one line — no wrapping or breaklines; width follows the terminal size when stdout is a tty (uncapped when piped), and only when a padded row still exceeds it does the widest flexible column truncate with `…`. `show` prints an aligned key/value block. |
| Exit codes | exit 0 on success, 1 on usage error, not-found, ambiguous reference, or grade failure. Errors prefixed `labyrinth:` on stderr. |

## Grading

Branch resolution per task: the bound `branch` — set by `attach`, any branch name, resolved in the project's registered repo. No name conventions and no discovery heuristics: a task with neither a bound branch nor a stored `commit_hash` has nothing to grade: the bare sweep skips it silently, and naming it explicitly (`labyrinth grade <task>`) grades it and reports `no branch bound`. Binding is by ref name, so rebases are transparent: the tip resolves fresh at grade time, and verdicts are content-based (sha-agnostic) — a history rewrite cannot flip a verdict, and a stamped `merged` task is closed history that is never re-graded. When the bound branch no longer resolves, the stored `commit_hash` (if any) takes over as the merge evidence: reachable from the repo's default branch means merged — a fallback for branch-name churn, not a content check (squash landings stay invisible to it).

A squash merge lands the branch's work as a brand-new commit on the target with no ancestry link to the branch tip, so `git branch --no-merged` / merge-base checks cannot see it. Verdicts are therefore content-based:

1. `git merge-base --is-ancestor` fast path.
2. `git diff <base>...<tip> --name-only` → touched paths; per-path blob equality filters fork-point noise; empty set → merged.
3. Per divergent path: 3-way `git merge-file` reproduction (branch blob into base's current blob, fork point as base) reproducing the target blob exactly → absorbed; else blob-in-history walk via `git log --find-object=<blob> <base> -- <path>`.
4. File-name containment in squash commits is deliberately insufficient — a straggler path may ride a different merge.
5. Containment in any other local branch (`git branch --contains <tip>`, self skipped) counts as merged.
6. Verdicts are memoized per tip sha, per invocation only; grading runs serially per task set.

Targets: default baseline `master`, integration `develop` falling back to baseline; `-d` auto-detects the default branch (`origin/HEAD` symref, else `master`, else `main`) as both; `-b <ref>` names both. `-d` and `-b` are mutually exclusive. Baselines default as above unless overridden by config or flags.

## Configuration

`~/.config/labyrinth/config.yaml`: `db_path` (default `~/.local/share/labyrinth/labyrinth.db`), `baseline` (default `master`), `integration` (default `develop`). Missing file tolerated; defaults apply.

## Build & release

- Version wiring: `make build` stamps the version with the most recent git tag; a plain `go build`/`go install` (no tags) reports `(devel)`.
- `make install` installs from the repo root and installs completion when `$SHELL` identifies bash, zsh, or fish; restart the shell to load it. Bash and zsh setup adds a small source block to the user's rc file; fish uses its native user completion directory. There is no distro/package-manager metadata in this repository, so system-wide package integration is left to downstream packagers.
- Standalone `go install` installs completion automatically on the first interactive, user-facing command when `$SHELL` identifies a supported shell; help, version, completion scripts, and piped invocations do not trigger installation. No external completion runtime dependency is required.
- Releases are git tags (`vX.Y.Z`) — the next `make build`/`make install` picks the newest tag up.
- `make test` runs the full test suite uncached, with the race detector enabled.
- `-v`/`version` output: the stamped version, or `(devel)`.
