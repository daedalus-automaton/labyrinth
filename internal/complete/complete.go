package complete

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/daedalus-garage/labyrinth/internal/git"
	"github.com/daedalus-garage/labyrinth/internal/store"
)

const (
	completionBash = `_labyrinth_complete() {
	    local IFS=$'\n'
    local cur="${COMP_WORDS[COMP_CWORD]}"
	    local -a prior candidates
	    if (( COMP_CWORD > 1 )); then
	        prior=("${COMP_WORDS[@]:1:COMP_CWORD-1}")
	    fi
	    mapfile -t candidates < <("${COMP_WORDS[0]}" __complete bash --cursor "$cur" -- "${prior[@]}")
    mapfile -t COMPREPLY < <(compgen -W "$(printf '%s\n' "${candidates[@]}")" -- "$cur")
}
complete -F _labyrinth_complete labyrinth
`

	completionZsh = `#compdef labyrinth
_labyrinth_complete() {
    local -a candidates
    local -a completions
    local -a prior
    local -a response
    if (( CURRENT > 2 )); then
        prior=("${(@)words[2,$((CURRENT - 1))]}")
    fi
    response=("${(@f)$($words[1] __complete zsh --cursor "$PREFIX" -- "${(@)prior}")}")
    for key in "${response[@]}"; do
        candidates+=("$key")
    done
    compadd -a candidates
}
compdef _labyrinth_complete labyrinth
`

	completionFish = `function __labyrinth_complete
	    set -l tokens (commandline -cx)
	    set -l current (commandline -ct)
	    if test (count $current) -eq 0
	        set current ""
	    end
	    set -l prior
	    if test (count $tokens) -gt 1
	        set prior $tokens[2..-1]
	    end
	    set -l completions ($tokens[1] __complete fish --cursor "$current" -- $prior)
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
		_, _ = os.Stdout.Write([]byte(completionBash))
	case "zsh":
		_, _ = os.Stdout.Write([]byte(completionZsh))
	case "fish":
		_, _ = os.Stdout.Write([]byte(completionFish))
	default:
		return fmt.Errorf("unsupported shell: %s", shell)
	}
	return nil
}

func InstallCompletions(shell, home string) error {
	if home == "" {
		return fmt.Errorf("cannot determine user home")
	}
	var dir, name, script string
	switch shell {
	case "bash":
		dir, name, script = filepath.Join(home, ".local/share/bash-completion/completions"), "labyrinth", completionBash
	case "zsh":
		dir, name, script = filepath.Join(home, ".local/share/zsh/site-functions"), "_labyrinth", completionZsh
	case "fish":
		dir, name, script = filepath.Join(home, ".config/fish/completions"), "labyrinth.fish", completionFish
	default:
		return fmt.Errorf("unsupported shell: %s", shell)
	}
	if err := installFile(filepath.Join(dir, name), script); err != nil {
		return err
	}
	switch shell {
	case "bash":
		return appendOnce(filepath.Join(home, ".bashrc"), `if [ -f "$HOME/.local/share/bash-completion/completions/labyrinth" ]; then
    . "$HOME/.local/share/bash-completion/completions/labyrinth"
fi
`)
	case "zsh":
		return appendOnce(filepath.Join(home, ".zshrc"), `if ! command -v compdef >/dev/null 2>&1; then
    autoload -Uz compinit && compinit
fi
if [ -r "$HOME/.local/share/zsh/site-functions/_labyrinth" ]; then
    source "$HOME/.local/share/zsh/site-functions/_labyrinth"
fi
`)
	}
	return nil
}

func installFile(path, content string) error {
	if existing, err := os.ReadFile(path); err == nil && string(existing) == content {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

func appendOnce(path, content string) error {
	existing, err := os.ReadFile(path)
	if err == nil && strings.Contains(string(existing), content) {
		return nil
	}
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if len(existing) > 0 && existing[len(existing)-1] != '\n' {
		if _, err := f.WriteString("\n"); err != nil {
			return err
		}
	}
	_, err = f.WriteString(content)
	return err
}

func RunComplete(ctx context.Context, st *store.Store, shell string, args []string) error {
	cursor := false
	current := ""
	if len(args) > 0 && args[0] == "--cursor" {
		if len(args) < 3 || args[2] != "--" {
			return fmt.Errorf("invalid completion cursor arguments")
		}
		cursor = true
		current = args[1]
		args = args[3:]
	}
	if cursor && len(args) == 0 {
		if strings.HasPrefix(current, "-") {
			for _, f := range []string{"-v", "--version", "-h", "--help"} {
				fmt.Println(f)
			}
		} else {
			printSubcommands()
		}
		return nil
	}
	if len(args) == 0 || args[0] == "" {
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
	if cursor {
		lastArg = current
	} else if len(subcmdArgs) > 0 {
		lastArg = subcmdArgs[len(subcmdArgs)-1]
	}

	if projectFlagAtCursor(st, subcmdArgs, cursor) {
		printProjectNames(st)
		return nil
	}

	if (subcmd == "new" || subcmd == "set") && valueFlagPending(subcmdArgs, cursor, "-e", "--effort") {
		printEfforts(st, getProjectFromArgs(subcmdArgs))
		return nil
	}

	if (subcmd == "new" || subcmd == "set") && valueFlagPending(subcmdArgs, cursor, "--priority") {
		printPriorities(st, getProjectFromArgs(subcmdArgs))
		return nil
	}

	switch subcmd {
	case "init", "projects", "completions", "version", "help":
		printFlags(subcmd)
	case "new":
		printFlags(subcmd)
	case "list":
		if valueFlagPending(subcmdArgs, cursor, "-S", "--sort") {
			printSortColumns()
		} else if valueFlagPending(subcmdArgs, cursor, "-s", "--state", "-h", "--hide") {
			printStates()
		} else {
			printFlags(subcmd)
		}
	case "show", "edit":
		if strings.HasPrefix(lastArg, "-") {
			printFlags(subcmd)
		} else if positionalCount(subcmdArgs, []string{"-p", "--project"}) == 0 {
			printTaskRefs(st, getProjectFromArgs(subcmdArgs))
		} else {
			printFlags(subcmd)
		}
	case "set":
		if strings.HasPrefix(lastArg, "-") {
			printFlags(subcmd)
		} else if positionalCount(subcmdArgs, []string{"-p", "--project", "--title", "--brief", "-e", "--effort", "--priority"}) == 0 {
			printTaskRefs(st, getProjectFromArgs(subcmdArgs))
		} else {
			printFlags(subcmd)
		}
	case "state":
		switch {
		case strings.HasPrefix(lastArg, "-"):
			printFlags(subcmd)
		case positionalCount(subcmdArgs, []string{"-p", "--project"}) == 0:
			printTaskRefs(st, getProjectFromArgs(subcmdArgs))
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
			printTaskRefs(st, getProjectFromArgs(subcmdArgs))
		case positionalCount(subcmdArgs, []string{"-p", "--project"}) == 1:
			printBranches(ctx, st, getProjectFromArgs(subcmdArgs))
		default:
			printFlags(subcmd)
		}
	case "defer", "delete", "index":
		if strings.HasPrefix(lastArg, "-") {
			printFlags(subcmd)
		} else if positionalCount(subcmdArgs, []string{"-p", "--project"}) == 0 {
			printTaskRefs(st, getProjectFromArgs(subcmdArgs))
		} else {
			printFlags(subcmd)
		}
	case "prune":
		if strings.HasPrefix(lastArg, "-") {
			printFlags(subcmd)
		} else {
			printTaskRefs(st, getProjectFromArgs(subcmdArgs))
		}
	case "branches":
		printFlags(subcmd)
	case "grade":
		if valueFlagPending(subcmdArgs, cursor, "-b", "--branch") {
			printBranches(ctx, st, getProjectFromArgs(subcmdArgs))
		} else if strings.HasPrefix(lastArg, "-") {
			printFlags(subcmd)
		} else {
			printTaskRefs(st, getProjectFromArgs(subcmdArgs))
		}
	default:
		printSubcommands()
	}
	return nil
}

func valueFlagAtCursor(args []string, flags ...string) bool {
	if len(args) == 0 {
		return false
	}
	for _, flag := range flags {
		if args[len(args)-1] == flag || len(args) > 1 && args[len(args)-2] == flag {
			return true
		}
	}
	return false
}

func projectFlagAtCursor(st *store.Store, args []string, cursor bool) bool {
	if cursor {
		return valueFlagPending(args, true, "-p", "--project")
	}
	if len(args) > 1 && (args[len(args)-2] == "-p" || args[len(args)-2] == "--project") && args[len(args)-1] != "" {
		projects, err := st.ListProjects()
		if err == nil {
			for _, p := range projects {
				if p.Name == args[len(args)-1] {
					return false
				}
			}
		}
	}
	return valueFlagAtCursor(args, "-p", "--project")
}

func valueFlagPending(args []string, cursor bool, flags ...string) bool {
	if !cursor {
		return valueFlagAtCursor(args, flags...)
	}
	if len(args) == 0 {
		return false
	}
	for _, flag := range flags {
		if args[len(args)-1] == flag {
			return true
		}
	}
	return false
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
		"new":         {"--brief", "--desc", "-p", "--project", "--effort", "-e", "--priority"},
		"list":        {"-s", "--state", "-S", "--sort", "--desc", "-b", "--branches", "-a", "--all", "-h", "--hide", "-p", "--project", "--json"},
		"projects":    {"--json"},
		"show":        {"--json", "-p", "--project"},
		"set":         {"--title", "--brief", "--effort", "-e", "--priority", "-p", "--project"},
		"edit":        {"-p", "--project"},
		"state":       {"-p", "--project"},
		"attach":      {"-p", "--project", "--commit"},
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
	states := []string{"filed", "started", "implemented", "merged", "indexed", "deleted", "deferred", "failed", "undefined"}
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

func resolveProjectForCompletion(st *store.Store, project string) string {
	if project != "" {
		return project
	}
	repoPath, err := git.RepoRoot()
	if err != nil {
		return ""
	}
	name := filepath.Base(repoPath)
	_, err = st.GetProject(name)
	if err != nil {
		return ""
	}
	return name
}

func printProjectNames(st *store.Store) {
	projects, err := st.ListProjects()
	if err != nil {
		return
	}
	for _, p := range projects {
		fmt.Println(p.Name)
	}
}

func printEfforts(st *store.Store, project string) {
	project = resolveProjectForCompletion(st, project)
	builtin := make(map[string]bool, len(store.EffortLevels))
	for _, l := range store.EffortLevels {
		fmt.Println(l)
		builtin[l] = true
	}
	if project == "" {
		return
	}
	efforts, err := st.GetDistinctEfforts(project)
	if err != nil {
		return
	}
	for _, e := range efforts {
		if !builtin[e] {
			fmt.Println(e)
		}
	}
}

func printPriorities(st *store.Store, project string) {
	project = resolveProjectForCompletion(st, project)
	builtin := make(map[string]bool, len(store.PriorityLevels))
	for _, l := range store.PriorityLevels {
		fmt.Println(l)
		builtin[l] = true
	}
	if project == "" {
		return
	}
	priorities, err := st.GetDistinctPriorities(project)
	if err != nil {
		return
	}
	for _, p := range priorities {
		if !builtin[p] {
			fmt.Println(p)
		}
	}
}

func printSortColumns() {
	for _, col := range []string{"id", "status", "effort", "priority", "slug", "changed"} {
		fmt.Println(col)
	}
}

func printTaskRefs(st *store.Store, project string) {
	project = resolveProjectForCompletion(st, project)
	if project == "" {
		return
	}
	tasks, err := st.ListTasks(project, "", "", false)
	if err != nil {
		return
	}
	for _, t := range tasks {
		fmt.Println(t.Slug)
		fmt.Println(fmt.Sprintf("%d", t.ID))
	}
}

func printBranches(ctx context.Context, st *store.Store, project string) {
	project = resolveProjectForCompletion(st, project)
	if project == "" {
		return
	}
	repoPath, err := st.GetProjectRepoPath(project)
	if err != nil {
		return
	}
	branches, err := git.ForEachRef(ctx, repoPath)
	if err != nil {
		return
	}
	for _, b := range branches {
		fmt.Println(b.Name)
	}
}
