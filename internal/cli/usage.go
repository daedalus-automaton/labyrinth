package cli

import (
	"fmt"
	"io"
)

func printUsageTo(w io.Writer) {
	fmt.Fprintln(w, `usage: labyrinth [-v | --version] [-h | --help]
       labyrinth init
       labyrinth new <title> --brief <text> --desc <text> [-p <project>] [--effort <level>] [--priority <level>]
       labyrinth list [-s <state>] [-S <column>] [--desc] [-b | --branches] [-a | --all] [-h | --hide <status>...] [--json] [-p <project>]
       labyrinth projects [--json]
       labyrinth show <task> [--json] [-p <project>]
       labyrinth set <task> [--title <t>] [--brief <b>] [--effort <level>] [--priority <level>] [-p <project>]
       labyrinth edit <task> [-p <project>]
       labyrinth state <task> <filed|started|implemented|merged|indexed|deleted|deferred|failed|undefined> [-p <project>]
       labyrinth attach <task> <branch-ref> [--commit <hash>] [-p <project>]
       labyrinth defer <task> [-p <project>]
       labyrinth delete <task> [-p <project>]
       labyrinth index <task> [-p <project>]
       labyrinth prune [<task>...] [-p <project>]
       labyrinth branches [-p <project>]
       labyrinth grade [task...] [-d | --default | -b | --branch <ref>] [--json] [-p <project>]
       labyrinth completions <bash|zsh|fish>
       labyrinth completions install [bash|zsh|fish]
       labyrinth version
       labyrinth help

run 'labyrinth help' for this message`)
}

type subFlag struct {
	short       string
	long        string
	placeholder string // value placeholder; empty for boolean flags
	usage       string
}

type subUsage struct {
	synopsis []string
	flags    []subFlag
}

// subUsageTable is hand-maintained in lockstep with the dispatch switch and
// inline flagDef literals in cli.go — the same discipline as the top-level
// block in printUsageTo. It serves both the per-command --help face (stdout,
// exit 0) and the usage shown after a flag parse failure (stderr).
var subUsageTable = map[string]subUsage{
	"init": {
		synopsis: []string{"usage: labyrinth init"},
	},
	"new": {
		synopsis: []string{"usage: labyrinth new <title> --brief <text> --desc <text> [-p <project>] [--effort <level>] [--priority <level>]"},
		flags: []subFlag{
			{long: "brief", placeholder: "text", usage: "brief description"},
			{long: "desc", placeholder: "text", usage: "full description"},
			{short: "p", long: "project", placeholder: "project", usage: "project name"},
			{short: "e", long: "effort", placeholder: "level", usage: "effort level (low|medium|high or custom)"},
			{long: "priority", placeholder: "level", usage: "priority level (low|medium|high or custom)"},
		},
	},
	"list": {
		synopsis: []string{"usage: labyrinth list [-s <state>] [-S <column>] [--desc] [-b | --branches] [-a | --all] [-h | --hide <status>...] [--json] [-p <project>]"},
		flags: []subFlag{
			{short: "p", long: "project", placeholder: "project", usage: "project name"},
			{short: "s", long: "state", placeholder: "state", usage: "state filter"},
			{short: "S", long: "sort", placeholder: "column", usage: "sort by column (id, status, effort, priority, slug, changed)"},
			{long: "desc", usage: "sort descending (inverts --sort)"},
			{long: "json", usage: "JSON output"},
			{short: "b", long: "branches", usage: "show BRANCH and COMMIT columns"},
			{short: "a", long: "all", usage: "include hidden statuses"},
			{short: "h", long: "hide", placeholder: "status", usage: "statuses to hide (repeatable, comma-separated)"},
		},
	},
	"projects": {
		synopsis: []string{"usage: labyrinth projects [--json]"},
		flags: []subFlag{
			{long: "json", usage: "JSON output"},
		},
	},
	"show": {
		synopsis: []string{"usage: labyrinth show <task> [--json] [-p <project>]"},
		flags: []subFlag{
			{short: "p", long: "project", placeholder: "project", usage: "project name"},
			{long: "json", usage: "JSON output"},
		},
	},
	"set": {
		synopsis: []string{"usage: labyrinth set <task> [--title <t>] [--brief <b>] [--effort <level>] [--priority <level>] [-p <project>]"},
		flags: []subFlag{
			{short: "p", long: "project", placeholder: "project", usage: "project name"},
			{long: "title", placeholder: "t", usage: "title"},
			{long: "brief", placeholder: "b", usage: "brief description"},
			{short: "e", long: "effort", placeholder: "level", usage: "effort level ('-' resets to low)"},
			{long: "priority", placeholder: "level", usage: "priority level ('-' resets to low)"},
		},
	},
	"edit": {
		synopsis: []string{"usage: labyrinth edit <task> [-p <project>]"},
		flags: []subFlag{
			{short: "p", long: "project", placeholder: "project", usage: "project name"},
		},
	},
	"state": {
		synopsis: []string{"usage: labyrinth state <task> <filed|started|implemented|merged|indexed|deleted|deferred|failed|undefined> [-p <project>]"},
		flags: []subFlag{
			{short: "p", long: "project", placeholder: "project", usage: "project name"},
		},
	},
	"attach": {
		synopsis: []string{"usage: labyrinth attach <task> <branch-ref> [--commit <hash>] [-p <project>]"},
		flags: []subFlag{
			{short: "p", long: "project", placeholder: "project", usage: "project name"},
			{long: "commit", placeholder: "hash", usage: "commit hash to record alongside the branch"},
		},
	},
	"defer": {
		synopsis: []string{"usage: labyrinth defer <task> [-p <project>]"},
		flags: []subFlag{
			{short: "p", long: "project", placeholder: "project", usage: "project name"},
		},
	},
	"delete": {
		synopsis: []string{"usage: labyrinth delete <task> [-p <project>]"},
		flags: []subFlag{
			{short: "p", long: "project", placeholder: "project", usage: "project name"},
		},
	},
	"index": {
		synopsis: []string{"usage: labyrinth index <task> [-p <project>]"},
		flags: []subFlag{
			{short: "p", long: "project", placeholder: "project", usage: "project name"},
		},
	},
	"prune": {
		synopsis: []string{"usage: labyrinth prune [<task>...] [-p <project>]"},
		flags: []subFlag{
			{short: "p", long: "project", placeholder: "project", usage: "project name"},
		},
	},
	"branches": {
		synopsis: []string{"usage: labyrinth branches [-p <project>]"},
		flags: []subFlag{
			{short: "p", long: "project", placeholder: "project", usage: "project name"},
		},
	},
	"grade": {
		synopsis: []string{"usage: labyrinth grade [task...] [-d | --default | -b | --branch <ref>] [--json] [-p <project>]"},
		flags: []subFlag{
			{short: "p", long: "project", placeholder: "project", usage: "project name"},
			{short: "d", long: "default", usage: "auto-detect default branch"},
			{short: "b", long: "branch", placeholder: "ref", usage: "branch ref"},
			{long: "json", usage: "JSON output"},
		},
	},
	"completions": {
		synopsis: []string{
			"usage: labyrinth completions <bash|zsh|fish>",
			"       labyrinth completions install [bash|zsh|fish]",
		},
	},
}

// printSubUsage writes one subcommand's usage block: its synopsis line(s)
// followed by its flag list. Commands with no flags (init, completions) print
// the synopsis only. Unknown subcommands print nothing.
func printSubUsage(w io.Writer, subcmd string) {
	u, ok := subUsageTable[subcmd]
	if !ok {
		return
	}
	for _, line := range u.synopsis {
		fmt.Fprintln(w, line)
	}
	if len(u.flags) == 0 {
		return
	}
	fmt.Fprintln(w, "\nflags:")
	cols := make([]string, len(u.flags))
	width := 0
	for i, f := range u.flags {
		cols[i] = subFlagColumn(f)
		if len(cols[i]) > width {
			width = len(cols[i])
		}
	}
	for i, f := range u.flags {
		fmt.Fprintf(w, "  %-*s  %s\n", width, cols[i], f.usage)
	}
}

func subFlagColumn(f subFlag) string {
	col := "    "
	if f.short != "" {
		col = "-" + f.short + ", "
	}
	col += "--" + f.long
	if f.placeholder != "" {
		col += " <" + f.placeholder + ">"
	}
	return col
}
