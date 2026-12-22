package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"github.com/daedalus-garage/labyrinth/internal/complete"
	"github.com/daedalus-garage/labyrinth/internal/config"
	"github.com/daedalus-garage/labyrinth/internal/store"
)

var version = "(devel)"

// effectiveVersion returns the ldflags-stamped version, or derives one from
// the build info when the binary was built without -ldflags (go install,
// go run, go test). Last resort stays "(devel)".
func effectiveVersion() string {
	if version != "" && version != "(devel)" {
		return version
	}
	info, ok := debug.ReadBuildInfo()
	if ok {
		if info.Main.Version != "" && info.Main.Version != "(devel)" {
			return info.Main.Version
		}
		if v := develVersionFromSettings(info.Settings); v != "" {
			return v
		}
	}
	return version
}

// develVersionFromSettings derives a dev version string from the VCS settings
// embedded by older Go toolchains (Go 1.18+) building from a git checkout.
// Returns "" when no revision was stamped.
func develVersionFromSettings(settings []debug.BuildSetting) string {
	var rev string
	dirty := false
	for _, s := range settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if rev == "" {
		return ""
	}
	if len(rev) > 12 {
		rev = rev[:12]
	}
	if dirty {
		return "devel-" + rev + "-dirty"
	}
	return "devel-" + rev
}

type RunOptions struct {
	ConfigDir string
	DBPath    string
	Args      []string
	Stdout    io.Writer
	Stderr    io.Writer
}

func Run(opts RunOptions) int {
	args := opts.Args
	if len(args) == 0 {
		args = os.Args[1:]
	}
	stdout := opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}

	if len(args) > 0 && (args[0] == "-v" || args[0] == "--version") {
		fmt.Fprintln(stdout, effectiveVersion())
		return 0
	}
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		printUsageTo(stdout)
		return 0
	}
	if len(args) < 1 {
		printUsageTo(stderr)
		return 1
	}
	subcmd := args[0]
	if subcmd == "help" {
		printUsageTo(stdout)
		return 0
	}
	if subcmd == "version" {
		fmt.Fprintln(stdout, effectiveVersion())
		return 0
	}
	if subcmd == "__complete" {
		if len(args) < 2 {
			return 1
		}
		shell := args[1]
		completeArgs := args[2:]
		cfg, err := config.LoadConfig(opts.ConfigDir)
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		dbPath := opts.DBPath
		if dbPath == "" {
			dbPath = cfg.DBPath
		}
		st, err := store.OpenStoreReadOnly(dbPath)
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		defer st.Close()
		ctx := context.Background()
		if err := complete.RunComplete(ctx, st, shell, completeArgs); err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		return 0
	}
	if subcmd == "completions" {
		if len(args) < 2 {
			fmt.Fprintln(stderr, "labyrinth: usage: labyrinth completions <bash|zsh|fish>")
			return 1
		}
		if err := complete.RunCompletions(args[1]); err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		return 0
	}

	cfg, err := config.LoadConfig(opts.ConfigDir)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	dbPath := opts.DBPath
	if dbPath == "" {
		dbPath = cfg.DBPath
	}
	st, pruned, err := store.OpenStore(dbPath)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	if pruned > 0 {
		fmt.Fprintf(stderr, "pruned %d task(s) past retention\n", pruned)
	}
	defer st.Close()

	ctx := context.Background()

	switch subcmd {
	case "init":
		return cmdInit(ctx, st, stdout, stderr)
	case "new":
		var brief, desc, project, group string
		subArgs, err := parseArgs(args[1:], []flagDef{
			{name: "brief", short: "", value: &brief, usage: "brief description"},
			{name: "desc", short: "", value: &desc, usage: "full description"},
			{name: "project", short: "p", value: &project, usage: "project name"},
			{name: "group", short: "g", value: &group, usage: "group path"},
		})
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		if len(subArgs) < 1 {
			fmt.Fprintln(stderr, "labyrinth: usage: labyrinth new <title> --brief <text> --desc <text> [-p <project>] [--group <path>]")
			return 1
		}
		if brief == "" {
			fmt.Fprintln(stderr, "labyrinth: --brief is required")
			return 1
		}
		if desc == "" {
			fmt.Fprintln(stderr, "labyrinth: --desc is required")
			return 1
		}
		return cmdNew(ctx, st, subArgs[0], brief, desc, group, project, stdout, stderr)
	case "list":
		var project, state, group string
		var jsonOut bool
		_, err := parseArgs(args[1:], []flagDef{
			{name: "project", short: "p", value: &project, usage: "project name"},
			{name: "state", short: "s", value: &state, usage: "state filter"},
			{name: "group", short: "g", value: &group, usage: "group filter"},
			{name: "json", short: "", value: &jsonOut, usage: "JSON output", isBool: true},
		})
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		return cmdList(ctx, st, project, state, group, jsonOut, stdout, stderr)
	case "projects":
		var jsonOut bool
		_, err := parseArgs(args[1:], []flagDef{
			{name: "json", short: "", value: &jsonOut, usage: "JSON output", isBool: true},
		})
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		return cmdProjects(ctx, st, jsonOut, stdout, stderr)
	case "show":
		var project string
		var jsonOut bool
		subArgs, err := parseArgs(args[1:], []flagDef{
			{name: "project", short: "p", value: &project, usage: "project name"},
			{name: "json", short: "", value: &jsonOut, usage: "JSON output", isBool: true},
		})
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		if len(subArgs) < 1 {
			fmt.Fprintln(stderr, "labyrinth: usage: labyrinth show <task> [--json] [-p <project>]")
			return 1
		}
		return cmdShow(ctx, st, subArgs[0], project, jsonOut, stdout, stderr)
	case "set":
		var project, title, brief, group string
		subArgs, err := parseArgs(args[1:], []flagDef{
			{name: "project", short: "p", value: &project, usage: "project name"},
			{name: "title", short: "", value: &title, usage: "title"},
			{name: "brief", short: "", value: &brief, usage: "brief description"},
			{name: "group", short: "", value: &group, usage: "group path"},
		})
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		if len(subArgs) < 1 {
			fmt.Fprintln(stderr, "labyrinth: usage: labyrinth set <task> [--title <t>] [--brief <b>] [--group <path>] [-p <project>]")
			return 1
		}
		return cmdSet(ctx, st, subArgs[0], title, brief, group, project, stderr)
	case "edit":
		var project string
		subArgs, err := parseArgs(args[1:], []flagDef{
			{name: "project", short: "p", value: &project, usage: "project name"},
		})
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		if len(subArgs) < 1 {
			fmt.Fprintln(stderr, "labyrinth: usage: labyrinth edit <task> [-p <project>]")
			return 1
		}
		return cmdEdit(ctx, st, subArgs[0], project, stderr)
	case "state":
		var project string
		subArgs, err := parseArgs(args[1:], []flagDef{
			{name: "project", short: "p", value: &project, usage: "project name"},
		})
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		if len(subArgs) < 2 {
			fmt.Fprintln(stderr, "labyrinth: usage: labyrinth state <task> <filed|started|implemented|merged|indexed|deleted|deferred|failed|undefined> [-p <project>]")
			return 1
		}
		return cmdState(ctx, st, subArgs[0], subArgs[1], project, stderr)
	case "attach":
		var project string
		subArgs, err := parseArgs(args[1:], []flagDef{
			{name: "project", short: "p", value: &project, usage: "project name"},
		})
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		if len(subArgs) < 2 {
			fmt.Fprintln(stderr, "labyrinth: usage: labyrinth attach <task> <branch-ref> [-p <project>]")
			return 1
		}
		return cmdAttach(ctx, st, subArgs[0], subArgs[1], project, stderr)
	case "defer":
		var project string
		subArgs, err := parseArgs(args[1:], []flagDef{
			{name: "project", short: "p", value: &project, usage: "project name"},
		})
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		if len(subArgs) < 1 {
			fmt.Fprintln(stderr, "labyrinth: usage: labyrinth defer <task> [-p <project>]")
			return 1
		}
		return cmdState(ctx, st, subArgs[0], "deferred", project, stderr)
	case "delete":
		var project string
		subArgs, err := parseArgs(args[1:], []flagDef{
			{name: "project", short: "p", value: &project, usage: "project name"},
		})
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		if len(subArgs) < 1 {
			fmt.Fprintln(stderr, "labyrinth: usage: labyrinth delete <task> [-p <project>]")
			return 1
		}
		return cmdState(ctx, st, subArgs[0], "deleted", project, stderr)
	case "index":
		var project string
		subArgs, err := parseArgs(args[1:], []flagDef{
			{name: "project", short: "p", value: &project, usage: "project name"},
		})
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		if len(subArgs) < 1 {
			fmt.Fprintln(stderr, "labyrinth: usage: labyrinth index <task> [-p <project>]")
			return 1
		}
		return cmdState(ctx, st, subArgs[0], "indexed", project, stderr)
	case "prune":
		var project string
		subArgs, err := parseArgs(args[1:], []flagDef{
			{name: "project", short: "p", value: &project, usage: "project name"},
		})
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		return cmdPrune(ctx, st, subArgs, project, stderr)
	case "branches":
		var project string
		_, err := parseArgs(args[1:], []flagDef{
			{name: "project", short: "p", value: &project, usage: "project name"},
		})
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		return cmdBranches(ctx, st, project, stdout, stderr)
	case "grade":
		var project, branch string
		var useDefault, jsonOut bool
		subArgs, err := parseArgs(args[1:], []flagDef{
			{name: "project", short: "p", value: &project, usage: "project name"},
			{name: "default", short: "d", value: &useDefault, usage: "auto-detect default branch", isBool: true},
			{name: "branch", short: "b", value: &branch, usage: "branch ref"},
			{name: "json", short: "", value: &jsonOut, usage: "JSON output", isBool: true},
		})
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		if useDefault && branch != "" {
			fmt.Fprintln(stderr, "labyrinth: -d/--default and -b/--branch are mutually exclusive")
			return 1
		}
		return cmdGrade(ctx, st, subArgs, project, useDefault, branch, cfg.Baseline, cfg.Integration, jsonOut, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "labyrinth: unknown command: %s\n", subcmd)
		printUsageTo(stderr)
		return 1
	}
}

func Main() int {
	return Run(RunOptions{
		ConfigDir: "",
		DBPath:    "",
		Args:      nil,
		Stdout:    os.Stdout,
		Stderr:    os.Stderr,
	})
}
