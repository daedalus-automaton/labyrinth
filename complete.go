package labyrinth

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	completionBash = `_labyrinth_complete() {
    local IFS=$'\n'
    local candidates=($("${COMP_WORDS[0]}" __complete bash "${COMP_WORDS[@]:1}"))
    COMPREPLY=("${candidates[@]}")
}
complete -F _labyrinth_complete labyrinth
`

	completionZsh = `#compdef labyrinth
_labyrinth_complete() {
    local -a candidates
    local -a completions
    local -a response
    response=("${(@f)$($words[1] __complete zsh "${words[@]:1}")}")
    for key in "${response[@]}"; do
        candidates+=("$key")
    done
    compadd -a candidates
}
compdef _labyrinth_complete labyrinth
`

	completionFish = `function __labyrinth_complete
    set -l tokens (commandline -opc)
    set -l completions ($tokens[1] __complete fish $tokens[2..-1])
    for completion in $completions
        echo $completion
    end
end
complete -c labyrinth -f -a '(__labyrinth_complete)'
`
)

func RunCompletions(shell string) error {
	switch shell {
	case "bash":
		fmt.Print(completionBash)
	case "zsh":
		fmt.Print(completionZsh)
	case "fish":
		fmt.Print(completionFish)
	default:
		return fmt.Errorf("unsupported shell: %s", shell)
	}
	return nil
}

func RunComplete(ctx context.Context, store *Store, shell string, args []string) error {
	if len(args) == 0 {
		printSubcommands()
		return nil
	}
	if strings.HasPrefix(args[0], "-") {
		for _, f := range []string{"-v", "--version", "-h", "--help"} {
			fmt.Println(f)
		}
		return nil
	}

	subcmd := args[0]
	subcmdArgs := args[1:]
	lastArg := ""
	if len(subcmdArgs) > 0 {
		lastArg = subcmdArgs[len(subcmdArgs)-1]
	}

	if lastArg == "-p" || lastArg == "--project" {
		printProjectNames(ctx, store)
		return nil
	}

	switch subcmd {
	case "init", "projects", "completions", "version", "help":
		printFlags(subcmd)
	case "new":
		if lastArg == "-g" || lastArg == "--group" {
			printGroupPaths(ctx, store, getProjectFromArgs(subcmdArgs))
		} else {
			printFlags(subcmd)
		}
	case "list":
		if lastArg == "-s" || lastArg == "--state" {
			printStates()
		} else if lastArg == "-g" || lastArg == "--group" {
			printGroupPaths(ctx, store, getProjectFromArgs(subcmdArgs))
		} else {
			printFlags(subcmd)
		}
	case "show", "edit":
		if strings.HasPrefix(lastArg, "-") {
			printFlags(subcmd)
		} else if positionalCount(subcmdArgs, []string{"-p", "--project"}) == 0 {
			printTaskRefs(ctx, store, getProjectFromArgs(subcmdArgs))
		} else {
			printFlags(subcmd)
		}
	case "set":
		if lastArg == "--group" {
			printGroupPaths(ctx, store, getProjectFromArgs(subcmdArgs))
		} else if strings.HasPrefix(lastArg, "-") {
			printFlags(subcmd)
		} else if positionalCount(subcmdArgs, []string{"-p", "--project", "--title", "--brief", "--group"}) == 0 {
			printTaskRefs(ctx, store, getProjectFromArgs(subcmdArgs))
		} else {
			printFlags(subcmd)
		}
	case "state":
		switch {
		case strings.HasPrefix(lastArg, "-"):
			printFlags(subcmd)
		case positionalCount(subcmdArgs, []string{"-p", "--project"}) == 0:
			printTaskRefs(ctx, store, getProjectFromArgs(subcmdArgs))
		case positionalCount(subcmdArgs, []string{"-p", "--project"}) == 1:
			printStates()
		default:
			printFlags(subcmd)
		}
	case "attach":
		switch {
		case strings.HasPrefix(lastArg, "-"):
			printFlags(subcmd)
		case positionalCount(subcmdArgs, []string{"-p", "--project"}) == 0:
			printTaskRefs(ctx, store, getProjectFromArgs(subcmdArgs))
		case positionalCount(subcmdArgs, []string{"-p", "--project"}) == 1:
			printBranches(ctx, store, getProjectFromArgs(subcmdArgs))
		default:
			printFlags(subcmd)
		}
	case "defer", "delete", "index":
		if strings.HasPrefix(lastArg, "-") {
			printFlags(subcmd)
		} else if positionalCount(subcmdArgs, []string{"-p", "--project"}) == 0 {
			printTaskRefs(ctx, store, getProjectFromArgs(subcmdArgs))
		} else {
			printFlags(subcmd)
		}
	case "prune":
		if strings.HasPrefix(lastArg, "-") {
			printFlags(subcmd)
		} else {
			printTaskRefs(ctx, store, getProjectFromArgs(subcmdArgs))
		}
	case "branches":
		printFlags(subcmd)
	case "grade":
		if lastArg == "-b" || lastArg == "--branch" {
			printBranches(ctx, store, getProjectFromArgs(subcmdArgs))
		} else if strings.HasPrefix(lastArg, "-") {
			printFlags(subcmd)
		} else {
			printTaskRefs(ctx, store, getProjectFromArgs(subcmdArgs))
		}
	default:
		printSubcommands()
	}
	return nil
}

func positionalCount(args []string, valueFlags []string) int {
	values := make(map[string]bool, len(valueFlags))
	for _, f := range valueFlags {
		values[f] = true
	}
	n := 0
	skipNext := false
	for _, a := range args {
		if skipNext {
			skipNext = false
			continue
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			skipNext = values[a]
			continue
		}
		n++
	}
	return n
}

func printSubcommands() {
	cmds := []string{"init", "new", "list", "projects", "show", "set", "edit", "state", "attach", "defer", "delete", "index", "prune", "branches", "grade", "completions", "version", "help"}
	for _, c := range cmds {
		fmt.Println(c)
	}
}

func printFlags(subcmd string) {
	flags := map[string][]string{
		"init":        {},
		"new":         {"--brief", "--desc", "-p", "--project", "--group", "-g"},
		"list":        {"-s", "--state", "-p", "--project", "-g", "--group", "--json"},
		"projects":    {"--json"},
		"show":        {"--json", "-p", "--project"},
		"set":         {"--title", "--brief", "--group", "-p", "--project"},
		"edit":        {"-p", "--project"},
		"state":       {"-p", "--project"},
		"attach":      {"-p", "--project"},
		"defer":       {"-p", "--project"},
		"delete":      {"-p", "--project"},
		"index":       {"-p", "--project"},
		"prune":       {"-p", "--project"},
		"branches":    {"-p", "--project"},
		"grade":       {"-d", "--default", "-b", "--branch", "-p", "--project", "--json"},
		"completions": {},
		"version":     {},
		"help":        {},
	}
	for _, f := range flags[subcmd] {
		fmt.Println(f)
	}
}

func printStates() {
	states := []string{"filed", "implemented", "merged", "indexed", "deleted", "deferred"}
	for _, s := range states {
		fmt.Println(s)
	}
}

func getProjectFromArgs(args []string) string {
	for i, a := range args {
		if (a == "-p" || a == "--project") && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func resolveProjectForCompletion(ctx context.Context, store *Store, project string) string {
	if project != "" {
		return project
	}
	repoPath, err := getRepoRootForCompletion()
	if err != nil {
		return ""
	}
	name := filepath.Base(repoPath)
	_, err = store.GetProject(name)
	if err != nil {
		return ""
	}
	return name
}

func getRepoRootForCompletion() (string, error) {
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func printProjectNames(ctx context.Context, store *Store) {
	projects, err := store.ListProjects()
	if err != nil {
		return
	}
	for _, p := range projects {
		fmt.Println(p.Name)
	}
}

func printGroupPaths(ctx context.Context, store *Store, project string) {
	project = resolveProjectForCompletion(ctx, store, project)
	if project == "" {
		return
	}
	groups, err := store.GetDistinctGroupPaths(project)
	if err != nil {
		return
	}
	for _, g := range groups {
		fmt.Println(g)
	}
}

func printTaskRefs(ctx context.Context, store *Store, project string) {
	project = resolveProjectForCompletion(ctx, store, project)
	if project == "" {
		return
	}
	tasks, err := store.ListTasks(project, "", "")
	if err != nil {
		return
	}
	for _, t := range tasks {
		fmt.Println(t.Slug)
		fmt.Println(fmt.Sprintf("%d", t.ID))
	}
}

func printBranches(ctx context.Context, store *Store, project string) {
	project = resolveProjectForCompletion(ctx, store, project)
	if project == "" {
		return
	}
	repoPath, err := store.GetProjectRepoPath(project)
	if err != nil {
		return
	}
	branches, err := ForEachRef(ctx, repoPath)
	if err != nil {
		return
	}
	for _, b := range branches {
		fmt.Println(b.Name)
	}
}
