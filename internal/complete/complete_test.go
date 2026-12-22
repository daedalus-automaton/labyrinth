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

	store.CreateTask("proj-a", "Task Alpha", "Brief", "Desc", "group/one")
	store.CreateTask("proj-a", "Task Beta", "Brief", "Desc", "group/two")
	store.CreateTask("proj-b", "Task Gamma", "Brief", "Desc", "group/one")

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

	expectedFlags := []string{"--brief", "--desc", "-p", "--project", "--group", "-g"}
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

func TestRunCompleteListGroupFlag(t *testing.T) {
	ctx := context.Background()
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := complete.RunComplete(ctx, store, "bash", []string{"list", "-p", "proj-a", "-g"})
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunComplete: %v", err)
	}

	if !strings.Contains(output, "group/one") {
		t.Errorf("missing group/one in output: %s", output)
	}
	if !strings.Contains(output, "group/two") {
		t.Errorf("missing group/two in output: %s", output)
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
	task, _ := store.CreateTask("testproj", "Test Task", "Brief", "Desc", "")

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

func TestRunCompleteSetGroupFlag(t *testing.T) {
	ctx := context.Background()
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := complete.RunComplete(ctx, store, "bash", []string{"set", "-p", "proj-a", "--group"})
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunComplete: %v", err)
	}

	if !strings.Contains(output, "group/one") {
		t.Errorf("missing group/one in output: %s", output)
	}
	if !strings.Contains(output, "group/two") {
		t.Errorf("missing group/two in output: %s", output)
	}
}

func TestRunCompleteSetNoGroupShort(t *testing.T) {
	ctx := context.Background()
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := complete.RunComplete(ctx, store, "bash", []string{"set", "-p", "proj-a", "-g"})
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunComplete: %v", err)
	}

	if !strings.Contains(output, "--title") {
		t.Errorf("set -g should fall back to set flags: %s", output)
	}
	if strings.Contains(output, "group/one") {
		t.Errorf("set has no -g; should not offer group paths: %s", output)
	}
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if line == "-g" {
			t.Errorf("set flag list should not contain -g: %s", output)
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

func TestRunCompleteNewGroupFlag(t *testing.T) {
	ctx := context.Background()
	store, _ := newTestStoreWithTasks(t)
	defer store.Close()

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := complete.RunComplete(ctx, store, "bash", []string{"new", "-p", "proj-a", "--group"})
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	output := buf.String()

	if err != nil {
		t.Fatalf("RunComplete: %v", err)
	}

	if !strings.Contains(output, "group/one") {
		t.Errorf("missing group/one in output: %s", output)
	}
	if !strings.Contains(output, "group/two") {
		t.Errorf("missing group/two in output: %s", output)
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
	if len(output) == 0 {
		t.Error("bash completion should not be empty")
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
	if len(output) == 0 {
		t.Error("zsh completion should not be empty")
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

func TestCompletionPathReadOnly(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	store.RegisterProject("testproj", "/path")
	store.CreateTask("testproj", "Task", "Brief", "Desc", "")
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
