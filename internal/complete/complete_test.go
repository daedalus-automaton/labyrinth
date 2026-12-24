package complete_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daedalus-garage/labyrinth/internal/complete"
	lstore "github.com/daedalus-garage/labyrinth/internal/store"
)

func newTestStoreWithTasks(t *testing.T) (*lstore.Store, string) {
	t.Helper()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}

	store.RegisterProject("proj-a", "/path/a")
	store.RegisterProject("proj-b", "/path/b")

	store.CreateTask("proj-a", "Task Alpha", "Brief", "Desc", "high", "")
	store.CreateTask("proj-a", "Task Beta", "Brief", "Desc", "sprint-critical", "")
	store.CreateTask("proj-b", "Task Gamma", "Brief", "Desc", "high", "")

	return store, dbPath
}

func completionLines(output string) map[string]bool {
	lines := make(map[string]bool)
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		lines[line] = true
	}
	return lines
}

func TestRunCompleteNoArgs(t *testing.T) {
	ctx := context.Background()
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := complete.RunComplete(ctx, store, "bash", []string{})
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunComplete: %v", err)
	}

	expectedCmds := []string{"init", "new", "list", "projects", "show", "set", "edit", "state", "attach", "defer", "delete", "index", "prune", "branches", "grade", "completions", "version", "help"}
	for _, cmd := range expectedCmds {
		if !strings.Contains(output, cmd) {
			t.Errorf("missing subcommand %q in output", cmd)
		}
	}
}

func TestRunCompleteEmptyCommandWord(t *testing.T) {
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	got := completionLines(captureComplete(t, store, []string{""}))
	if !got["init"] || !got["new"] {
		t.Errorf("empty initial word should offer subcommands, got %v", got)
	}
}

func TestRunCompleteSubcommandFlags(t *testing.T) {
	ctx := context.Background()
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := complete.RunComplete(ctx, store, "bash", []string{"new"})
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunComplete: %v", err)
	}

	expectedFlags := []string{"--brief", "--desc", "-p", "--project", "--effort", "-e", "--priority"}
	for _, flag := range expectedFlags {
		if !strings.Contains(output, flag) {
			t.Errorf("missing flag %q in output for 'new'", flag)
		}
	}
}

func TestRunCompleteShowTaskRefs(t *testing.T) {
	ctx := context.Background()
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := complete.RunComplete(ctx, store, "bash", []string{"show", "-p", "proj-a"})
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunComplete: %v", err)
	}

	if !strings.Contains(output, "task-alpha") {
		t.Errorf("missing task-alpha in output: %s", output)
	}
	if !strings.Contains(output, "task-beta") {
		t.Errorf("missing task-beta in output: %s", output)
	}
	if !strings.Contains(output, "1") {
		t.Errorf("missing task ID in output: %s", output)
	}
}

func TestRunCompleteShowFlagsIncludeProject(t *testing.T) {
	ctx := context.Background()
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := complete.RunComplete(ctx, store, "bash", []string{"show", "task-alpha"})
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunComplete: %v", err)
	}

	lines := completionLines(output)
	for _, flag := range []string{"--json", "-p", "--project"} {
		if !lines[flag] {
			t.Errorf("missing flag %q as its own line in show output: %s", flag, output)
		}
	}
}

func TestRunCompleteStateStates(t *testing.T) {
	ctx := context.Background()
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := complete.RunComplete(ctx, store, "bash", []string{"state", "task-alpha"})
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunComplete: %v", err)
	}

	expectedStates := []string{"filed", "started", "implemented", "merged", "indexed", "deleted", "deferred", "failed", "undefined"}
	for _, state := range expectedStates {
		if !strings.Contains(output, state) {
			t.Errorf("missing state %q in output", state)
		}
	}
}

func TestRunCompleteListProjectFlag(t *testing.T) {
	ctx := context.Background()
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := complete.RunComplete(ctx, store, "bash", []string{"list", "-p"})
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunComplete: %v", err)
	}

	if !strings.Contains(output, "proj-a") {
		t.Errorf("missing proj-a in output: %s", output)
	}
	if !strings.Contains(output, "proj-b") {
		t.Errorf("missing proj-b in output: %s", output)
	}
}

func TestRunCompleteListStateFlag(t *testing.T) {
	ctx := context.Background()
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := complete.RunComplete(ctx, store, "bash", []string{"list", "-s"})
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunComplete: %v", err)
	}

	expectedStates := []string{"filed", "started", "implemented", "merged", "indexed", "deleted", "deferred", "failed", "undefined"}
	for _, state := range expectedStates {
		if !strings.Contains(output, state) {
			t.Errorf("missing state %q in output", state)
		}
	}
}

// The hide flag's value position offers the same nine states as -s.
func TestRunCompleteListHideFlagOffersStates(t *testing.T) {
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	output := captureComplete(t, store, []string{"list", "-h"})

	expectedStates := []string{"filed", "started", "implemented", "merged", "indexed", "deleted", "deferred", "failed", "undefined"}
	for _, state := range expectedStates {
		if !strings.Contains(output, state) {
			t.Errorf("missing state %q in output for 'list -h': %s", state, output)
		}
	}
}

func TestRunCompletePartialStateValue(t *testing.T) {
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	got := completionLines(captureComplete(t, store, []string{"list", "--state", "fil"}))
	if !got["filed"] || !got["started"] {
		t.Errorf("partial state should offer state candidates, got %v", got)
	}
	if got["--json"] {
		t.Errorf("partial state should not offer flags, got %v", got)
	}
}

// list carries no effort filter or flag (strict CRU): a -e value position on
// list must not offer effort candidates, only the plain list flags.
func TestRunCompleteListNoEffortCompletion(t *testing.T) {
	ctx := context.Background()
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := complete.RunComplete(ctx, store, "bash", []string{"list", "-p", "proj-a", "-e"})
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunComplete: %v", err)
	}

	for _, candidate := range []string{"low", "medium", "high", "sprint-critical"} {
		if strings.Contains(output, candidate) {
			t.Errorf("list has no effort flag; should not offer %q: %s", candidate, output)
		}
	}
	lines := completionLines(output)
	for _, flag := range []string{"-s", "--state", "-p", "--project", "--json", "-S", "--sort", "--desc"} {
		if !lines[flag] {
			t.Errorf("list -e should fall back to list flags, missing %q: %s", flag, output)
		}
	}
	if lines["-e"] || lines["--effort"] {
		t.Errorf("list should not offer an effort flag: %s", output)
	}
}

func TestRunCompleteAttachBranches(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	repoPath := filepath.Join(tmpDir, "repo")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	err = initGitRepoForComplete(repoPath)
	if err != nil {
		t.Fatalf("initGitRepo: %v", err)
	}

	store.RegisterProject("repo", repoPath)

	err = createBranchForComplete(ctx, repoPath, "feature/test-branch", "master")
	if err != nil {
		t.Fatalf("createBranch: %v", err)
	}

	t.Chdir(repoPath)

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err = complete.RunComplete(ctx, store, "bash", []string{"attach", "task-ref"})
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunComplete: %v", err)
	}

	if !strings.Contains(output, "feature/test-branch") {
		t.Errorf("missing branch in output: %s", output)
	}
	if !strings.Contains(output, "master") {
		t.Errorf("missing master in output: %s", output)
	}
}

func TestRunCompleteGradeBranches(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	repoPath := filepath.Join(tmpDir, "repo")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	err = initGitRepoForComplete(repoPath)
	if err != nil {
		t.Fatalf("initGitRepo: %v", err)
	}

	store.RegisterProject("testproj", repoPath)

	err = createBranchForComplete(ctx, repoPath, "feature/grade-branch", "master")
	if err != nil {
		t.Fatalf("createBranch: %v", err)
	}

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err = complete.RunComplete(ctx, store, "bash", []string{"grade", "-p", "testproj", "-b"})
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunComplete: %v", err)
	}

	if !strings.Contains(output, "feature/grade-branch") {
		t.Errorf("missing branch in output: %s", output)
	}
}

func TestRunCompleteGradeTaskRefs(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	repoPath := filepath.Join(tmpDir, "repo")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	err = initGitRepoForComplete(repoPath)
	if err != nil {
		t.Fatalf("initGitRepo: %v", err)
	}

	store.RegisterProject("testproj", repoPath)
	task, _ := store.CreateTask("testproj", "Test Task", "Brief", "Desc", "", "")

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err = complete.RunComplete(ctx, store, "bash", []string{"grade", "-p", "testproj"})
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunComplete: %v", err)
	}

	if !strings.Contains(output, task.Slug) {
		t.Errorf("missing task slug in output: %s", output)
	}
	if !strings.Contains(output, fmt.Sprintf("%d", task.ID)) {
		t.Errorf("missing task ID in output: %s", output)
	}
	if strings.Contains(output, "master") {
		t.Errorf("master branch should not appear for task refs: %s", output)
	}
}

// effortCandidates are what a --effort/-e value position offers: the three
// built-in levels plus every distinct non-builtin effort stored in the project.
var effortCandidates = []string{"low", "medium", "high", "sprint-critical"}

func captureComplete(t *testing.T, store *lstore.Store, args []string) string {
	return captureCompleteForShell(t, store, "bash", args)
}

func captureCompleteForShell(t *testing.T, store *lstore.Store, shell string, args []string) string {
	t.Helper()
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := complete.RunComplete(context.Background(), store, shell, args)
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	if err != nil {
		t.Fatalf("RunComplete %v: %v", args, err)
	}
	return buf.String()
}

func assertEffortCandidates(t *testing.T, output string) {
	t.Helper()
	got := completionLines(output)
	if len(got) != len(effortCandidates) {
		t.Errorf("expected exactly %v, got %v (output: %q)", effortCandidates, got, output)
	}
	for _, cand := range effortCandidates {
		if !got[cand] {
			t.Errorf("missing effort candidate %q in output: %s", cand, output)
		}
	}
	for _, other := range []string{"proj-a", "task-alpha", "--title", "-p"} {
		if got[other] {
			t.Errorf("effort candidates should not include %q: %s", other, output)
		}
	}
}

func TestRunCompleteSetEffortCandidates(t *testing.T) {
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	for _, lastArg := range []string{"--effort", "-e"} {
		output := captureComplete(t, store, []string{"set", "-p", "proj-a", lastArg})
		assertEffortCandidates(t, output)
	}
}

func TestRunCompleteNewEffortCandidates(t *testing.T) {
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	for _, lastArg := range []string{"--effort", "-e"} {
		output := captureComplete(t, store, []string{"new", "-p", "proj-a", lastArg})
		assertEffortCandidates(t, output)
	}
}

func TestRunCompletePartialFlagValues(t *testing.T) {
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	for _, args := range [][]string{
		{"new", "-p", "proj"},
		{"new", "--project", ""},
	} {
		got := completionLines(captureComplete(t, store, args))
		for _, project := range []string{"proj-a", "proj-b"} {
			if !got[project] {
				t.Errorf("%v should offer project %q, got %v", args, project, got)
			}
		}
		if got["--brief"] {
			t.Errorf("%v should offer project names, not flags: %v", args, got)
		}
	}

	assertEffortCandidates(t, captureComplete(t, store, []string{"new", "-p", "proj-a", "--effort", "h"}))
	got := completionLines(captureComplete(t, store, []string{"new", "--effort", ""}))
	for _, effort := range []string{"low", "medium", "high"} {
		if !got[effort] {
			t.Errorf("effort completion without a project should include builtin %q: %v", effort, got)
		}
	}
	if got["sprint-critical"] || len(got) != 3 {
		t.Errorf("effort completion without a project should not leak custom project values: %v", got)
	}
}

func TestRunCompleteCursorProjectValue(t *testing.T) {
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	got := completionLines(captureComplete(t, store, []string{"--cursor", "proj-a", "--", "show", "-p"}))
	if !got["proj-a"] || !got["proj-b"] || got["task-alpha"] {
		t.Errorf("cursor on project value should offer projects, got %v", got)
	}
}

func TestRunCompleteCursorSeparatesPrefixAcrossShells(t *testing.T) {
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	for _, shell := range []string{"bash", "zsh", "fish"} {
		for _, tc := range []struct {
			name, prefix string
			prior        []string
			want, avoid  []string
		}{
			{"project flag", "-p", []string{"new"}, []string{"--project", "--effort"}, []string{"proj-a"}},
			{"project value", "", []string{"new", "-p"}, []string{"proj-a", "proj-b"}, []string{"--effort"}},
			{"effort flag", "--effort", []string{"new"}, []string{"--effort", "--brief"}, []string{"low", "medium", "high"}},
			{"effort value without project", "h", []string{"new", "--effort"}, []string{"low", "medium", "high"}, []string{"sprint-critical", "proj-a", "--brief"}},
			{"effort value with project", "h", []string{"new", "-p", "proj-a", "--effort"}, []string{"low", "medium", "high", "sprint-critical"}, []string{"proj-b", "--brief"}},
		} {
			t.Run(shell+"/"+tc.name, func(t *testing.T) {
				args := append([]string{"--cursor", tc.prefix, "--"}, tc.prior...)
				got := completionLines(captureCompleteForShell(t, store, shell, args))
				for _, candidate := range tc.want {
					if !got[candidate] {
						t.Errorf("missing candidate %q: %v", candidate, got)
					}
				}
				for _, candidate := range tc.avoid {
					if got[candidate] {
						t.Errorf("unexpected candidate %q: %v", candidate, got)
					}
				}
			})
		}
	}
}

func TestRunCompleteAllProjectPositions(t *testing.T) {
	ctx := context.Background()
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	for _, cmd := range []string{"new", "list", "show", "set", "edit", "state", "attach", "defer", "delete", "index", "prune", "branches", "grade"} {
		oldStdout := os.Stdout
		r, w, _ := os.Pipe()
		os.Stdout = w
		err := complete.RunComplete(ctx, store, "bash", []string{cmd, "-p"})
		w.Close()
		os.Stdout = oldStdout
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		output := buf.String()

		if err != nil {
			t.Fatalf("RunComplete %s: %v", cmd, err)
		}
		if !strings.Contains(output, "proj-a") || !strings.Contains(output, "proj-b") {
			t.Errorf("%s -p should offer project names, got: %s", cmd, output)
		}
	}
}

func TestRunCompletePositionZeroFlags(t *testing.T) {
	ctx := context.Background()
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := complete.RunComplete(ctx, store, "bash", []string{"-v"})
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunComplete: %v", err)
	}

	lines := completionLines(output)
	for _, flag := range []string{"-v", "--version", "-h", "--help"} {
		if !lines[flag] {
			t.Errorf("missing %q as its own line in position-0 output: %s", flag, output)
		}
	}
}

func TestRunCompleteNewProjectFlag(t *testing.T) {
	ctx := context.Background()
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := complete.RunComplete(ctx, store, "bash", []string{"new", "-p"})
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunComplete: %v", err)
	}

	if !strings.Contains(output, "proj-a") {
		t.Errorf("missing proj-a in output: %s", output)
	}
	if !strings.Contains(output, "proj-b") {
		t.Errorf("missing proj-b in output: %s", output)
	}
}

func TestRunCompletionsBash(t *testing.T) {
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := complete.RunCompletions("bash")
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunCompletions: %v", err)
	}

	if !strings.Contains(output, "_labyrinth_complete") {
		t.Errorf("missing bash completion function")
	}
	if !strings.Contains(output, "complete -F _labyrinth_complete labyrinth") {
		t.Errorf("missing complete command")
	}
	if !strings.Contains(output, `"${COMP_WORDS[0]}"`) {
		t.Errorf("COMP_WORDS[0] should be quoted in bash glue: %s", output)
	}
	if !strings.Contains(output, "compgen -W") {
		t.Errorf("bash glue should filter candidates by the current word: %s", output)
	}
	if !strings.Contains(output, `local IFS=$'\n'`) {
		t.Errorf("bash glue should split candidates only on newlines: %s", output)
	}
	if !strings.Contains(output, `__complete bash --cursor "$cur" --`) {
		t.Errorf("bash glue should pass current prefix separately from prior args: %s", output)
	}
	if !strings.Contains(output, `COMP_WORDS[@]:1:COMP_CWORD-1`) {
		t.Errorf("bash glue should exclude the current word from prior args: %s", output)
	}
	if len(output) == 0 {
		t.Error("bash completion should not be empty")
	}
}

func TestBashCompletionPreservesSpaceCandidates(t *testing.T) {
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := complete.RunCompletions("bash")
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	if err != nil {
		t.Fatalf("RunCompletions: %v", err)
	}

	script := buf.String() + `
labyrinth() {
    printf 'my project\nother\n'
}
COMP_WORDS=(labyrinth my)
COMP_CWORD=1
_labyrinth_complete
printf '%s\n' "${COMPREPLY[@]}"
`
	cmd := exec.Command("bash")
	cmd.Stdin = strings.NewReader(script)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run bash completion: %v: %s", err, output)
	}
	if string(output) != "my project\n" {
		t.Errorf("candidate with a space was split: %q", output)
	}
}

func TestRunCompletionsZsh(t *testing.T) {
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := complete.RunCompletions("zsh")
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunCompletions: %v", err)
	}

	if !strings.Contains(output, "#compdef labyrinth") {
		t.Errorf("missing zsh compdef")
	}
	if !strings.Contains(output, "compadd") {
		t.Errorf("missing compadd")
	}
	if !strings.Contains(output, `__complete zsh --cursor "$PREFIX" --`) {
		t.Errorf("zsh glue should pass current prefix separately from prior args: %s", output)
	}
	if !strings.Contains(output, `words[2,$((CURRENT - 1))]`) {
		t.Errorf("zsh glue should exclude the current word from prior args: %s", output)
	}
	if len(output) == 0 {
		t.Error("zsh completion should not be empty")
	}
}

func TestZshCompletionPreservesArgumentBoundaries(t *testing.T) {
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh is not installed")
	}

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err = complete.RunCompletions("zsh")
	w.Close()
	os.Stdout = oldStdout
	var body bytes.Buffer
	_, _ = io.Copy(&body, r)
	if err != nil {
		t.Fatalf("RunCompletions: %v", err)
	}

	script := `autoload -Uz compinit
compinit -u
` + body.String() + `
labyrinth() {
    if [[ "$6" == new && "$7" == --effort ]]; then
        print -rl -- low medium high
    else
        print -rl -- invalid-arguments
    fi
}
compadd() {
    print -rl -- "${(@)response}"
}
words=(labyrinth new --effort h)
CURRENT=4
PREFIX=h
_labyrinth_complete
`
	cmd := exec.Command(zsh, "-f")
	cmd.Stdin = strings.NewReader(script)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run Zsh completion: %v: %s", err, output)
	}
	if got, want := strings.TrimSpace(string(output)), "low\nmedium\nhigh"; got != want {
		t.Errorf("Zsh should pass each prior word separately; got %q, want %q", got, want)
	}
}

func TestRunCompletionsFish(t *testing.T) {
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := complete.RunCompletions("fish")
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunCompletions: %v", err)
	}

	if !strings.Contains(output, "__labyrinth_complete") {
		t.Errorf("missing fish completion function")
	}
	if !strings.Contains(output, "complete -c labyrinth") {
		t.Errorf("missing complete command")
	}
	if !strings.Contains(output, "$tokens[1]") {
		t.Errorf("fish glue should invoke via $tokens[1] (invoked name): %s", output)
	}
	if !strings.Contains(output, "$tokens[2..-1]") {
		t.Errorf("fish glue should strip the command token ($tokens[2..-1]): %s", output)
	}
	if !strings.Contains(output, `__complete fish --cursor "$current" --`) {
		t.Errorf("fish glue should pass current prefix separately from prior args: %s", output)
	}
	if !strings.Contains(output, "commandline -cx") || !strings.Contains(output, "commandline -ct") {
		t.Errorf("fish glue should read prior tokens and current token separately: %s", output)
	}
	if strings.Contains(output, "labyrinth __complete") {
		t.Errorf("fish glue should not hardcode the labyrinth name: %s", output)
	}
	if len(output) == 0 {
		t.Error("fish completion should not be empty")
	}
}

func TestRunCompletionsUnknownShell(t *testing.T) {
	err := complete.RunCompletions("unknown")
	if err == nil {
		t.Fatal("expected error for unknown shell")
	}
	if !strings.Contains(err.Error(), "unsupported shell") {
		t.Errorf("wrong error: %v", err)
	}
}

func TestInstallCompletions(t *testing.T) {
	for _, tc := range []struct {
		shell, relativePath, marker, profile, profileMarker string
	}{
		{"bash", ".local/share/bash-completion/completions/labyrinth", "complete -F _labyrinth_complete", ".bashrc", `. "$HOME/.local/share/bash-completion/completions/labyrinth"`},
		{"zsh", ".local/share/zsh/site-functions/_labyrinth", "#compdef labyrinth", ".zshrc", "autoload -Uz compinit"},
		{"fish", ".config/fish/completions/labyrinth.fish", "complete -c labyrinth", "", ""},
	} {
		t.Run(tc.shell, func(t *testing.T) {
			home := t.TempDir()
			if tc.profile != "" {
				if err := os.WriteFile(filepath.Join(home, tc.profile), []byte("existing shell config\n"), 0o644); err != nil {
					t.Fatalf("create profile: %v", err)
				}
			}
			if err := complete.InstallCompletions(tc.shell, home); err != nil {
				t.Fatalf("InstallCompletions: %v", err)
			}
			path := filepath.Join(home, tc.relativePath)
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read completion: %v", err)
			}
			if !strings.Contains(string(got), tc.marker) {
				t.Errorf("completion is missing %q:\n%s", tc.marker, got)
			}
			if tc.profile == "" {
				return
			}
			profile := filepath.Join(home, tc.profile)
			before, err := os.ReadFile(profile)
			if err != nil {
				t.Fatalf("read profile: %v", err)
			}
			if !strings.Contains(string(before), tc.profileMarker) {
				t.Errorf("profile is missing %q: %s", tc.profileMarker, before)
			}
			if !strings.HasPrefix(string(before), "existing shell config\n") {
				t.Errorf("existing profile content was not preserved: %s", before)
			}
			if err := complete.InstallCompletions(tc.shell, home); err != nil {
				t.Fatalf("reinstall: %v", err)
			}
			after, err := os.ReadFile(profile)
			if err != nil {
				t.Fatalf("read profile after reinstall: %v", err)
			}
			if string(after) != string(before) {
				t.Errorf("reinstall changed profile:\nbefore: %q\nafter: %q", before, after)
			}
		})
	}

	if err := complete.InstallCompletions("unknown", t.TempDir()); err == nil {
		t.Fatal("expected unsupported shell error")
	}
	if err := complete.InstallCompletions("bash", ""); err == nil {
		t.Fatal("expected missing home error")
	}
}

func TestCompletionPathReadOnly(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	store.RegisterProject("testproj", "/path")
	store.CreateTask("testproj", "Task", "Brief", "Desc", "", "")
	store.Close()

	originalData, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatalf("read original: %v", err)
	}

	roStore, err := lstore.OpenStoreReadOnly(dbPath)
	if err != nil {
		t.Fatalf("OpenStoreReadOnly: %v", err)
	}

	err = complete.RunComplete(ctx, roStore, "bash", []string{"show", "task"})
	if err != nil {
		t.Fatalf("RunComplete: %v", err)
	}
	roStore.Close()

	newData, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatalf("read new: %v", err)
	}

	if !bytes.Equal(originalData, newData) {
		t.Error("database modified during completion (should be read-only)")
	}
}

func initGitRepoForComplete(repoPath string) error {
	if err := os.MkdirAll(repoPath, 0o755); err != nil {
		return err
	}
	ctx := context.Background()

	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@example.com"},
		{"git", "config", "user.name", "Test User"},
		{"git", "commit", "--allow-empty", "-m", "Initial commit"},
	}

	for _, args := range cmds {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = repoPath
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("%s: %w: %s", strings.Join(args, " "), err, string(out))
		}
	}
	return nil
}

func createBranchForComplete(ctx context.Context, repoPath, branchName, startPoint string) error {
	cmd := exec.CommandContext(ctx, "git", "branch", branchName, startPoint)
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git branch: %w: %s", err, string(out))
	}
	return nil
}

// A -S/--sort value position on list offers exactly the valid sort columns,
// not states, projects or flags.
func TestRunCompleteListSortColumns(t *testing.T) {
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	for _, lastArg := range []string{"-S", "--sort"} {
		got := completionLines(captureComplete(t, store, []string{"list", "-p", "proj-a", lastArg}))
		for _, col := range []string{"id", "status", "effort", "priority", "slug", "changed"} {
			if !got[col] {
				t.Errorf("list %s should offer sort column %q: %v", lastArg, col, got)
			}
		}
		if len(got) != 6 {
			t.Errorf("list %s should offer exactly the six sort columns, got %v", lastArg, got)
		}
		if got["filed"] || got["proj-a"] || got["--json"] {
			t.Errorf("sort completion should not leak states, projects or flags: %v", got)
		}
	}
}

// --priority value completion mirrors --effort: the three built-in levels
// plus every distinct non-builtin priority stored in the project.
func TestRunCompletePriorityCandidates(t *testing.T) {
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	if _, err := store.CreateTask("proj-a", "Task Urgent", "Brief", "Desc", "", "urgent"); err != nil {
		t.Fatalf("CreateTask with custom priority: %v", err)
	}

	want := []string{"low", "medium", "high", "urgent"}
	for _, args := range [][]string{
		{"set", "-p", "proj-a", "--priority"},
		{"new", "-p", "proj-a", "--priority"},
	} {
		got := completionLines(captureComplete(t, store, args))
		if len(got) != len(want) {
			t.Errorf("%v: expected exactly %v, got %v", args, want, got)
		}
		for _, cand := range want {
			if !got[cand] {
				t.Errorf("%v: missing priority candidate %q: %v", args, cand, got)
			}
		}
		if got["proj-a"] || got["task-alpha"] || got["--title"] {
			t.Errorf("%v: priority candidates should not include projects, tasks or flags: %v", args, got)
		}
	}
}
