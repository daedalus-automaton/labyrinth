package labyrinth

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var version = "(devel)"

type flagDef struct {
	name   string
	short  string
	value  any
	usage  string
	isBool bool
}

func parseArgs(args []string, flags []flagDef) (positionals []string, err error) {
	i := 0
	for i < len(args) {
		arg := args[i]
		if strings.HasPrefix(arg, "--") {
			name := arg[2:]
			if idx := strings.Index(name, "="); idx >= 0 {
				val := name[idx+1:]
				name = name[:idx]
				found := false
				for _, f := range flags {
					if f.name == name && !f.isBool {
						*(f.value.(*string)) = val
						found = true
						break
					}
				}
				if !found {
					return nil, fmt.Errorf("unknown flag: --%s", name)
				}
			} else {
				found := false
				for _, f := range flags {
					if f.name == name {
						if f.isBool {
							*(f.value.(*bool)) = true
						} else {
							i++
							if i >= len(args) {
								return nil, fmt.Errorf("flag --%s requires a value", name)
							}
							*(f.value.(*string)) = args[i]
						}
						found = true
						break
					}
				}
				if !found {
					return nil, fmt.Errorf("unknown flag: --%s", name)
				}
			}
		} else if strings.HasPrefix(arg, "-") && len(arg) > 1 {
			for j := 1; j < len(arg); j++ {
				name := string(arg[j])
				found := false
				for _, f := range flags {
					if f.short == name {
						if f.isBool {
							*(f.value.(*bool)) = true
						} else {
							i++
							if i >= len(args) {
								return nil, fmt.Errorf("flag -%s requires a value", name)
							}
							*(f.value.(*string)) = args[i]
						}
						found = true
						break
					}
				}
				if !found {
					return nil, fmt.Errorf("unknown flag: -%s", name)
				}
			}
		} else {
			positionals = append(positionals, arg)
		}
		i++
	}
	return positionals, nil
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
		fmt.Fprintln(stdout, version)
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
		fmt.Fprintln(stdout, version)
		return 0
	}
	if subcmd == "__complete" {
		if len(args) < 2 {
			return 1
		}
		shell := args[1]
		completeArgs := args[2:]
		cfg, err := LoadConfig(opts.ConfigDir)
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		dbPath := opts.DBPath
		if dbPath == "" {
			dbPath = cfg.DBPath
		}
		store, err := OpenStoreReadOnly(dbPath)
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		defer store.Close()
		ctx := context.Background()
		if err := RunComplete(ctx, store, shell, completeArgs); err != nil {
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
		if err := RunCompletions(args[1]); err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		return 0
	}

	cfg, err := LoadConfig(opts.ConfigDir)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	dbPath := opts.DBPath
	if dbPath == "" {
		dbPath = cfg.DBPath
	}
	store, pruned, err := OpenStore(dbPath)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	if pruned > 0 {
		fmt.Fprintf(stderr, "pruned %d task(s) past retention\n", pruned)
	}
	defer store.Close()

	ctx := context.Background()

	switch subcmd {
	case "init":
		return cmdInit(ctx, store, stdout, stderr)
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
		return cmdNew(ctx, store, subArgs[0], brief, desc, group, project, stdout, stderr)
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
		return cmdList(ctx, store, project, state, group, jsonOut, stdout, stderr)
	case "projects":
		var jsonOut bool
		_, err := parseArgs(args[1:], []flagDef{
			{name: "json", short: "", value: &jsonOut, usage: "JSON output", isBool: true},
		})
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		return cmdProjects(ctx, store, jsonOut, stdout, stderr)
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
		return cmdShow(ctx, store, subArgs[0], project, jsonOut, stdout, stderr)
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
		return cmdSet(ctx, store, subArgs[0], title, brief, group, project, stderr)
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
		return cmdEdit(ctx, store, subArgs[0], project, stderr)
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
			fmt.Fprintln(stderr, "labyrinth: usage: labyrinth state <task> <filed|implemented|merged|indexed|deleted|deferred> [-p <project>]")
			return 1
		}
		return cmdState(ctx, store, subArgs[0], subArgs[1], project, stderr)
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
		return cmdAttach(ctx, store, subArgs[0], subArgs[1], project, stderr)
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
		return cmdState(ctx, store, subArgs[0], "deferred", project, stderr)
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
		return cmdState(ctx, store, subArgs[0], "deleted", project, stderr)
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
		return cmdState(ctx, store, subArgs[0], "indexed", project, stderr)
	case "prune":
		var project string
		subArgs, err := parseArgs(args[1:], []flagDef{
			{name: "project", short: "p", value: &project, usage: "project name"},
		})
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		return cmdPrune(ctx, store, subArgs, project, stderr)
	case "branches":
		var project string
		_, err := parseArgs(args[1:], []flagDef{
			{name: "project", short: "p", value: &project, usage: "project name"},
		})
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		return cmdBranches(ctx, store, project, stdout, stderr)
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
		return cmdGrade(ctx, store, subArgs, project, useDefault, branch, cfg.Baseline, cfg.Integration, jsonOut, stdout, stderr)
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

func printUsageTo(w io.Writer) {
	fmt.Fprintln(w, `usage: labyrinth [-v | --version] [-h | --help]
       labyrinth init
       labyrinth new <title> --brief <text> --desc <text> [-p <project>] [--group <path>]
       labyrinth list [-s <state>] [--json] [-p <project>] [--group <path>]
       labyrinth projects [--json]
       labyrinth show <task> [--json] [-p <project>]
       labyrinth set <task> [--title <t>] [--brief <b>] [--group <path>] [-p <project>]
       labyrinth edit <task> [-p <project>]
       labyrinth state <task> <filed|implemented|merged|indexed|deleted|deferred> [-p <project>]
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

run 'labyrinth help' for this message`)
}

func resolveProject(ctx context.Context, store *Store, project string) (string, error) {
	if project != "" {
		_, err := store.GetProject(project)
		return project, err
	}
	repoPath, err := getRepoRoot()
	if err != nil {
		return "", fmt.Errorf("no project: run labyrinth init inside a repo, or pass -p <project>")
	}
	name := filepath.Base(repoPath)
	_, err = store.GetProject(name)
	if err != nil {
		return "", fmt.Errorf("unknown project: %s — run labyrinth init in the repo, or pass -p <project>", name)
	}
	return name, nil
}

func getRepoRoot() (string, error) {
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func cmdInit(ctx context.Context, store *Store, stdout, stderr io.Writer) int {
	repoPath, err := getRepoRoot()
	if err != nil {
		fmt.Fprintln(stderr, "labyrinth: not a git repository")
		return 1
	}
	name := filepath.Base(repoPath)
	if err := store.RegisterProject(name, repoPath); err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "registered project %s at %s\n", name, repoPath)
	return 0
}

func cmdNew(ctx context.Context, store *Store, title, brief, desc, group, project string, stdout, stderr io.Writer) int {
	if project == "" {
		repoPath, err := getRepoRoot()
		if err != nil {
			fmt.Fprintln(stderr, "labyrinth: no project: run labyrinth init inside a repo, or pass -p <project>")
			return 1
		}
		project = filepath.Base(repoPath)
		if _, err := store.GetProject(project); err != nil {
			if err := store.RegisterProject(project, repoPath); err != nil {
				fmt.Fprintf(stderr, "labyrinth: %v\n", err)
				return 1
			}
		}
	} else {
		if _, err := store.GetProject(project); err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
	}
	task, err := store.CreateTask(project, title, brief, desc, group)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "%d %s\n", task.ID, task.Slug)
	return 0
}

func cmdList(ctx context.Context, store *Store, project, state, group string, jsonOut bool, stdout, stderr io.Writer) int {
	project, err := resolveProject(ctx, store, project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	tasks, err := store.ListTasks(project, state, group)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	if jsonOut {
		data, err := ToJSONList(tasks)
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, string(data))
	} else {
		isTTY := isTerminal(stdout)
		RenderListTable(tasks, stdout, isTTY)
	}
	return 0
}

func cmdProjects(ctx context.Context, store *Store, jsonOut bool, stdout, stderr io.Writer) int {
	projects, err := store.ListProjects()
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	counts := make(map[string][2]int)
	for _, p := range projects {
		o, c, err := store.GetProjectTaskCounts(p.Name)
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		counts[p.Name] = [2]int{o, c}
	}
	if jsonOut {
		data, err := ToJSONProjects(projects, counts)
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, string(data))
	} else {
		isTTY := isTerminal(stdout)
		RenderProjectsTable(projects, counts, stdout, isTTY)
	}
	return 0
}

func cmdShow(ctx context.Context, store *Store, ref, project string, jsonOut bool, stdout, stderr io.Writer) int {
	project, err := resolveProject(ctx, store, project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	task, err := store.ResolveTaskRef(project, ref)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	if jsonOut {
		data, err := ToJSONShow(task)
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, string(data))
	} else {
		RenderShow(task, stdout)
	}
	return 0
}

func cmdSet(ctx context.Context, store *Store, ref, title, brief, group, project string, stderr io.Writer) int {
	project, err := resolveProject(ctx, store, project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	task, err := store.ResolveTaskRef(project, ref)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	var t, b, g *string
	if title != "" {
		t = &title
	}
	if brief != "" {
		b = &brief
	}
	if group != "" {
		if group == "-" {
			empty := ""
			g = &empty
		} else {
			g = &group
		}
	}
	if err := store.UpdateTaskFields(task.ID, t, b, g); err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	return 0
}

func cmdEdit(ctx context.Context, store *Store, ref, project string, stderr io.Writer) int {
	project, err := resolveProject(ctx, store, project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	task, err := store.ResolveTaskRef(project, ref)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	editorParts := strings.Fields(os.Getenv("EDITOR"))
	if len(editorParts) == 0 {
		fmt.Fprintln(stderr, "labyrinth: $EDITOR not set")
		return 1
	}
	tmpFile, err := os.CreateTemp("", "labyrinth-*.md")
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)
	if _, err := tmpFile.WriteString(task.FullDesc); err != nil {
		tmpFile.Close()
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	tmpFile.Close()
	cmd := exec.Command(editorParts[0], append(editorParts[1:], tmpPath)...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(stderr, "labyrinth: editor failed: %v\n", err)
		return 1
	}
	content, err := os.ReadFile(tmpPath)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	if err := store.UpdateTaskFullDesc(task.ID, string(content)); err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	return 0
}

func cmdState(ctx context.Context, store *Store, ref, status, project string, stderr io.Writer) int {
	validStates := map[string]bool{
		"filed": true, "implemented": true, "merged": true,
		"indexed": true, "deleted": true, "deferred": true,
	}
	if !validStates[status] {
		fmt.Fprintf(stderr, "labyrinth: invalid state: %s (must be one of: filed, implemented, merged, indexed, deleted, deferred)\n", status)
		return 1
	}
	project, err := resolveProject(ctx, store, project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	task, err := store.ResolveTaskRef(project, ref)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	if err := store.UpdateTaskStatus(task.ID, status); err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	return 0
}

func cmdAttach(ctx context.Context, store *Store, ref, branch, project string, stderr io.Writer) int {
	project, err := resolveProject(ctx, store, project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	task, err := store.ResolveTaskRef(project, ref)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	repoPath, err := store.GetProjectRepoPath(project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	exists, err := BranchExists(ctx, repoPath, branch)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	if !exists {
		fmt.Fprintf(stderr, "labyrinth: branch not found: %s\n", branch)
		return 1
	}
	if err := store.UpdateTaskBranch(task.ID, branch); err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	return 0
}

func cmdPrune(ctx context.Context, store *Store, args []string, project string, stderr io.Writer) int {
	project, err := resolveProject(ctx, store, project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	var ids []int64
	for _, ref := range args {
		task, err := store.ResolveTaskRef(project, ref)
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		ids = append(ids, task.ID)
	}
	count, err := store.PruneTasks(ids)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	if count > 0 {
		fmt.Fprintf(stderr, "pruned %d task(s)\n", count)
	}
	return 0
}

func cmdBranches(ctx context.Context, store *Store, project string, stdout, stderr io.Writer) int {
	project, err := resolveProject(ctx, store, project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	repoPath, err := store.GetProjectRepoPath(project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	branches, err := ForEachRef(ctx, repoPath)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	tasks, err := store.ListTasks(project, "", "")
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	taskMap := make(map[string]*Task)
	for _, t := range tasks {
		if t.Branch != "" {
			taskMap[t.Branch] = t
		}
	}
	isTTY := isTerminal(stdout)
	RenderBranches(branches, taskMap, stdout, isTTY)
	return 0
}

func cmdGrade(ctx context.Context, store *Store, taskRefs []string, project string, useDefault bool, branchRef, baseline, integration string, jsonOut bool, stdout, stderr io.Writer) int {
	project, err := resolveProject(ctx, store, project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	results, err := store.GradeTasks(ctx, project, taskRefs, branchRef, integration, baseline, useDefault)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	hasFailure := false
	for _, r := range results {
		if !r.Merged && r.Branch != "" {
			hasFailure = true
		}
	}
	if jsonOut {
		data, err := ToJSONGrade(results)
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, string(data))
	} else {
		isTTY := isTerminal(stdout)
		RenderGrade(results, stdout, isTTY)
	}
	if hasFailure {
		return 1
	}
	return 0
}

func isTerminal(w io.Writer) bool {
	return getTermWidth(w) > 0
}
