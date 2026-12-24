package grade_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/daedalus-garage/labyrinth/internal/git"
	"github.com/daedalus-garage/labyrinth/internal/grade"
	lstore "github.com/daedalus-garage/labyrinth/internal/store"
)

func newTestStoreWithRepo(t *testing.T) (*lstore.Store, string, string) {
	t.Helper()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	repoPath := filepath.Join(tmpDir, "repo")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}

	err = initGitRepo(repoPath)
	if err != nil {
		t.Fatalf("initGitRepo: %v", err)
	}

	store.RegisterProject("testproj", repoPath)

	return store, dbPath, repoPath
}

func initGitRepo(repoPath string) error {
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

func createCommit(ctx context.Context, repoPath, message, fileName, content string) (string, error) {
	filePath := filepath.Join(repoPath, fileName)
	if err := os.WriteFile(filePath, []byte(content), 0o644); err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "git", "add", fileName)
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("git add: %w: %s", err, string(out))
	}
	cmd = exec.CommandContext(ctx, "git", "commit", "-m", message)
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("git commit: %w: %s", err, string(out))
	}
	return git.RevParse(ctx, repoPath, "HEAD")
}

func createBranch(ctx context.Context, repoPath, branchName, startPoint string) error {
	cmd := exec.CommandContext(ctx, "git", "branch", branchName, startPoint)
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git branch: %w: %s", err, string(out))
	}
	return nil
}

func checkoutBranch(ctx context.Context, repoPath, branchName string) error {
	cmd := exec.CommandContext(ctx, "git", "checkout", branchName)
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git checkout: %w: %s", err, string(out))
	}
	return nil
}

func mergeBranch(ctx context.Context, repoPath, branchName, message string) error {
	cmd := exec.CommandContext(ctx, "git", "merge", "--no-ff", branchName, "-m", message)
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git merge: %w: %s", err, string(out))
	}
	return nil
}

func squashMergeBranch(ctx context.Context, repoPath, branchName, message string) error {
	cmd := exec.CommandContext(ctx, "git", "merge", "--squash", branchName)
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git merge --squash: %w: %s", err, string(out))
	}
	cmd = exec.CommandContext(ctx, "git", "commit", "-m", message)
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git commit after squash: %w: %s", err, string(out))
	}
	return nil
}

func deleteBranch(ctx context.Context, repoPath, branchName string) error {
	cmd := exec.CommandContext(ctx, "git", "branch", "-D", branchName)
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git branch -D: %w: %s", err, string(out))
	}
	return nil
}

func expireReflogsAndGC(ctx context.Context, repoPath string) error {
	cmd := exec.CommandContext(ctx, "git", "reflog", "expire", "--expire=now", "--all")
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git reflog expire: %w: %s", err, string(out))
	}
	cmd = exec.CommandContext(ctx, "git", "gc", "--prune=now")
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git gc: %w: %s", err, string(out))
	}
	return nil
}

func TestGradeFastPathMerge(t *testing.T) {
	ctx := context.Background()
	store, _, repoPath := newTestStoreWithRepo(t)
	defer store.Close()

	_, err := createCommit(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranch(ctx, repoPath, "feature/fast", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}

	err = checkoutBranch(ctx, repoPath, "feature/fast")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	_, err = createCommit(ctx, repoPath, "Feature work", "feature.txt", "feature content")
	if err != nil {
		t.Fatalf("feature commit: %v", err)
	}

	err = checkoutBranch(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}

	err = mergeBranch(ctx, repoPath, "feature/fast", "Merge feature/fast")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	task, err := store.CreateTask("testproj", "Fast Path Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	err = store.UpdateTaskBranch(task.ID, "feature/fast")
	if err != nil {
		t.Fatalf("UpdateTaskBranch: %v", err)
	}
	err = store.UpdateTaskStatus(task.ID, "implemented")
	if err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	results, err := grade.GradeTasks(ctx, store, "testproj", []string{strconv.FormatInt(task.ID, 10)}, "", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if !results[0].Merged {
		t.Errorf("expected merged=true, got false")
	}
	if results[0].Message != "merged" {
		t.Errorf("message: got %q, want %q", results[0].Message, "merged")
	}

	updatedTask, _ := store.GetTaskByID(task.ID)
	if updatedTask.Status != "merged" {
		t.Errorf("task status not updated to merged: %q", updatedTask.Status)
	}
}

func TestGradeSquashMerge(t *testing.T) {
	ctx := context.Background()
	store, _, repoPath := newTestStoreWithRepo(t)
	defer store.Close()

	_, err := createCommit(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranch(ctx, repoPath, "feature/squash", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}

	err = checkoutBranch(ctx, repoPath, "feature/squash")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	_, err = createCommit(ctx, repoPath, "Feature work", "feature.txt", "feature content")
	if err != nil {
		t.Fatalf("feature commit: %v", err)
	}

	err = checkoutBranch(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}

	err = squashMergeBranch(ctx, repoPath, "feature/squash", "Squash feature/squash")
	if err != nil {
		t.Fatalf("squash merge: %v", err)
	}

	task, err := store.CreateTask("testproj", "Squash Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	err = store.UpdateTaskBranch(task.ID, "feature/squash")
	if err != nil {
		t.Fatalf("UpdateTaskBranch: %v", err)
	}
	err = store.UpdateTaskStatus(task.ID, "implemented")
	if err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	results, err := grade.GradeTasks(ctx, store, "testproj", []string{strconv.FormatInt(task.ID, 10)}, "", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if !results[0].Merged {
		t.Errorf("expected merged=true for squash merge, got false: %s", results[0].Message)
	}
}

func TestGradeNotMerged(t *testing.T) {
	ctx := context.Background()
	store, _, repoPath := newTestStoreWithRepo(t)
	defer store.Close()

	_, err := createCommit(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranch(ctx, repoPath, "feature/notmerged", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}

	err = checkoutBranch(ctx, repoPath, "feature/notmerged")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	_, err = createCommit(ctx, repoPath, "Feature work", "feature.txt", "feature content")
	if err != nil {
		t.Fatalf("feature commit: %v", err)
	}

	err = checkoutBranch(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}

	task, err := store.CreateTask("testproj", "Not Merged Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	err = store.UpdateTaskBranch(task.ID, "feature/notmerged")
	if err != nil {
		t.Fatalf("UpdateTaskBranch: %v", err)
	}
	err = store.UpdateTaskStatus(task.ID, "implemented")
	if err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	results, err := grade.GradeTasks(ctx, store, "testproj", []string{strconv.FormatInt(task.ID, 10)}, "", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Merged {
		t.Errorf("expected merged=false, got true")
	}
	if results[0].Message != "not merged" {
		t.Errorf("message: got %q, want %q", results[0].Message, "not merged")
	}

	updatedTask, _ := store.GetTaskByID(task.ID)
	if updatedTask.Status != "implemented" {
		t.Errorf("task status should remain implemented: %q", updatedTask.Status)
	}
}

func TestGradeNoBranch(t *testing.T) {
	ctx := context.Background()
	store, _, _ := newTestStoreWithRepo(t)
	defer store.Close()

	task, err := store.CreateTask("testproj", "No Branch Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	err = store.UpdateTaskStatus(task.ID, "implemented")
	if err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	results, err := grade.GradeTasks(ctx, store, "testproj", []string{strconv.FormatInt(task.ID, 10)}, "", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Merged {
		t.Errorf("expected merged=false for no branch")
	}
	if results[0].Message != "no branch bound" {
		t.Errorf("message: got %q, want %q", results[0].Message, "no branch bound")
	}
}

func TestGradeBranchNotFound(t *testing.T) {
	ctx := context.Background()
	store, _, _ := newTestStoreWithRepo(t)
	defer store.Close()

	task, err := store.CreateTask("testproj", "Bad Branch Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	err = store.UpdateTaskBranch(task.ID, "nonexistent-branch")
	if err != nil {
		t.Fatalf("UpdateTaskBranch: %v", err)
	}
	err = store.UpdateTaskStatus(task.ID, "implemented")
	if err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	results, err := grade.GradeTasks(ctx, store, "testproj", []string{strconv.FormatInt(task.ID, 10)}, "", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Merged {
		t.Errorf("expected merged=false for missing branch")
	}
	if !strings.Contains(results[0].Message, "branch not found") {
		t.Errorf("message: got %q, want branch not found", results[0].Message)
	}
}

func TestGradeClosedStateNotRegraded(t *testing.T) {
	ctx := context.Background()
	store, _, repoPath := newTestStoreWithRepo(t)
	defer store.Close()

	_, err := createCommit(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranch(ctx, repoPath, "feature/closed", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}

	err = checkoutBranch(ctx, repoPath, "feature/closed")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	_, err = createCommit(ctx, repoPath, "Feature work", "feature.txt", "feature content")
	if err != nil {
		t.Fatalf("feature commit: %v", err)
	}

	err = checkoutBranch(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}

	err = mergeBranch(ctx, repoPath, "feature/closed", "Merge feature/closed")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	task, err := store.CreateTask("testproj", "Closed Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	err = store.UpdateTaskBranch(task.ID, "feature/closed")
	if err != nil {
		t.Fatalf("UpdateTaskBranch: %v", err)
	}
	err = store.UpdateTaskStatus(task.ID, "indexed")
	if err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	results, err := grade.GradeTasks(ctx, store, "testproj", []string{strconv.FormatInt(task.ID, 10)}, "", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 0 {
		t.Errorf("expected 0 results for closed state, got %d", len(results))
	}

	updatedTask, _ := store.GetTaskByID(task.ID)
	if updatedTask.Status != "indexed" {
		t.Errorf("task status should remain indexed: %q", updatedTask.Status)
	}
}

func TestGradeStartedTask(t *testing.T) {
	ctx := context.Background()
	store, _, repoPath := newTestStoreWithRepo(t)
	defer store.Close()

	_, err := createCommit(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranch(ctx, repoPath, "feature/started", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}

	err = checkoutBranch(ctx, repoPath, "feature/started")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	_, err = createCommit(ctx, repoPath, "Feature work", "feature.txt", "feature content")
	if err != nil {
		t.Fatalf("feature commit: %v", err)
	}

	err = checkoutBranch(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}

	err = mergeBranch(ctx, repoPath, "feature/started", "Merge feature/started")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	task, err := store.CreateTask("testproj", "Started Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	err = store.UpdateTaskBranch(task.ID, "feature/started")
	if err != nil {
		t.Fatalf("UpdateTaskBranch: %v", err)
	}
	err = store.UpdateTaskStatus(task.ID, "started")
	if err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	results, err := grade.GradeTasks(ctx, store, "testproj", []string{strconv.FormatInt(task.ID, 10)}, "", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if !results[0].Merged {
		t.Errorf("expected merged=true, got false")
	}

	updatedTask, _ := store.GetTaskByID(task.ID)
	if updatedTask.Status != "merged" {
		t.Errorf("task status not updated to merged: %q", updatedTask.Status)
	}
}

func TestGradeFailedTaskNotGraded(t *testing.T) {
	ctx := context.Background()
	store, _, repoPath := newTestStoreWithRepo(t)
	defer store.Close()

	_, err := createCommit(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranch(ctx, repoPath, "feature/failed", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}

	err = checkoutBranch(ctx, repoPath, "feature/failed")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	_, err = createCommit(ctx, repoPath, "Feature work", "feature.txt", "feature content")
	if err != nil {
		t.Fatalf("feature commit: %v", err)
	}

	err = checkoutBranch(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}

	err = mergeBranch(ctx, repoPath, "feature/failed", "Merge feature/failed")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	task, err := store.CreateTask("testproj", "Failed Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	err = store.UpdateTaskBranch(task.ID, "feature/failed")
	if err != nil {
		t.Fatalf("UpdateTaskBranch: %v", err)
	}
	err = store.UpdateTaskStatus(task.ID, "failed")
	if err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	results, err := grade.GradeTasks(ctx, store, "testproj", []string{strconv.FormatInt(task.ID, 10)}, "", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 0 {
		t.Errorf("expected 0 results for failed state, got %d", len(results))
	}

	updatedTask, _ := store.GetTaskByID(task.ID)
	if updatedTask.Status != "failed" {
		t.Errorf("task status should remain failed: %q", updatedTask.Status)
	}
}

func TestGradeAllFiledImplemented(t *testing.T) {
	ctx := context.Background()
	store, _, repoPath := newTestStoreWithRepo(t)
	defer store.Close()

	_, err := createCommit(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranch(ctx, repoPath, "feature/one", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "feature/one")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	_, err = createCommit(ctx, repoPath, "Work one", "one.txt", "one")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}
	err = mergeBranch(ctx, repoPath, "feature/one", "Merge one")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	err = createBranch(ctx, repoPath, "feature/two", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "feature/two")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	_, err = createCommit(ctx, repoPath, "Work two", "two.txt", "two")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}

	t1, _ := store.CreateTask("testproj", "Task One", "B", "D", "", "")
	store.UpdateTaskBranch(t1.ID, "feature/one")
	store.UpdateTaskStatus(t1.ID, "implemented")

	t2, _ := store.CreateTask("testproj", "Task Two", "B", "D", "", "")
	store.UpdateTaskBranch(t2.ID, "feature/two")
	store.UpdateTaskStatus(t2.ID, "filed")

	t3, _ := store.CreateTask("testproj", "Task Three", "B", "D", "", "")
	store.UpdateTaskStatus(t3.ID, "merged")

	results, err := grade.GradeTasks(ctx, store, "testproj", nil, "", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 2 {
		t.Fatalf("expected 2 results (only filed/implemented), got %d", len(results))
	}

	mergedCount := 0
	for _, r := range results {
		if r.Merged {
			mergedCount++
		}
	}
	if mergedCount != 1 {
		t.Errorf("expected exactly 1 merged task, got %d", mergedCount)
	}
}

func TestGradeContainmentInOtherBranch(t *testing.T) {
	ctx := context.Background()
	store, _, repoPath := newTestStoreWithRepo(t)
	defer store.Close()

	_, err := createCommit(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranch(ctx, repoPath, "feature/absorbed", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}

	err = checkoutBranch(ctx, repoPath, "feature/absorbed")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	_, err = createCommit(ctx, repoPath, "Work", "feature.txt", "absorbed content")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	tipSHA, _ := git.RevParse(ctx, repoPath, "feature/absorbed")

	err = checkoutBranch(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}

	err = createBranch(ctx, repoPath, "other/container", "master")
	if err != nil {
		t.Fatalf("create container branch: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "other/container")
	if err != nil {
		t.Fatalf("checkout container: %v", err)
	}

	err = mergeBranch(ctx, repoPath, "feature/absorbed", "Merge absorbed into container")
	if err != nil {
		t.Fatalf("merge into container: %v", err)
	}

	err = checkoutBranch(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}

	task, err := store.CreateTask("testproj", "Contained Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	err = store.UpdateTaskBranch(task.ID, "feature/absorbed")
	if err != nil {
		t.Fatalf("UpdateTaskBranch: %v", err)
	}
	err = store.UpdateTaskStatus(task.ID, "implemented")
	if err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	results, err := grade.GradeTasks(ctx, store, "testproj", []string{strconv.FormatInt(task.ID, 10)}, "", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if !results[0].Merged {
		t.Errorf("expected merged=true via containment in other branch, tipSHA=%s", tipSHA)
	}
	if !strings.Contains(results[0].Message, "merged") {
		t.Errorf("message: %q", results[0].Message)
	}
}

func TestGradePrunedTip(t *testing.T) {
	ctx := context.Background()
	store, _, repoPath := newTestStoreWithRepo(t)
	defer store.Close()

	_, err := createCommit(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranch(ctx, repoPath, "feature/pruned", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}

	err = checkoutBranch(ctx, repoPath, "feature/pruned")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	_, err = createCommit(ctx, repoPath, "Work", "feature.txt", "pruned content")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	_, _ = git.RevParse(ctx, repoPath, "feature/pruned")

	err = checkoutBranch(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}

	err = deleteBranch(ctx, repoPath, "feature/pruned")
	if err != nil {
		t.Fatalf("delete branch: %v", err)
	}

	err = expireReflogsAndGC(ctx, repoPath)
	if err != nil {
		t.Fatalf("expire/gc: %v", err)
	}

	_, err = git.RevParse(ctx, repoPath, "feature/pruned")
	if err == nil {
		t.Fatal("branch should not exist after prune")
	}

	task, err := store.CreateTask("testproj", "Pruned Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	err = store.UpdateTaskBranch(task.ID, "feature/pruned")
	if err != nil {
		t.Fatalf("UpdateTaskBranch: %v", err)
	}
	err = store.UpdateTaskStatus(task.ID, "implemented")
	if err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	results, err := grade.GradeTasks(ctx, store, "testproj", []string{strconv.FormatInt(task.ID, 10)}, "", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Merged {
		t.Errorf("expected merged=false for pruned tip")
	}
	if !strings.Contains(results[0].Message, "branch not found") {
		t.Errorf("message: got %q, want branch not found", results[0].Message)
	}

	updatedTask, _ := store.GetTaskByID(task.ID)
	if updatedTask.Status != "implemented" {
		t.Errorf("task status should remain implemented: %q", updatedTask.Status)
	}
}

func TestGradeForkPointNoiseFiltered(t *testing.T) {
	ctx := context.Background()
	store, _, repoPath := newTestStoreWithRepo(t)
	defer store.Close()

	_, err := createCommit(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranch(ctx, repoPath, "feature/noise", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}

	err = checkoutBranch(ctx, repoPath, "feature/noise")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	_, err = createCommit(ctx, repoPath, "Feature work", "feature.txt", "feature content")
	if err != nil {
		t.Fatalf("feature commit: %v", err)
	}

	err = checkoutBranch(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}

	_, err = createCommit(ctx, repoPath, "Unrelated change on master", "other.txt", "other content")
	if err != nil {
		t.Fatalf("master commit: %v", err)
	}

	err = squashMergeBranch(ctx, repoPath, "feature/noise", "Squash feature/noise")
	if err != nil {
		t.Fatalf("squash merge: %v", err)
	}

	task, err := store.CreateTask("testproj", "Noise Filter Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	err = store.UpdateTaskBranch(task.ID, "feature/noise")
	if err != nil {
		t.Fatalf("UpdateTaskBranch: %v", err)
	}
	err = store.UpdateTaskStatus(task.ID, "implemented")
	if err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	results, err := grade.GradeTasks(ctx, store, "testproj", []string{strconv.FormatInt(task.ID, 10)}, "", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if !results[0].Merged {
		t.Errorf("expected merged=true despite fork-point noise")
	}
}

func TestGradeTargetSelectionDefault(t *testing.T) {
	ctx := context.Background()
	store, _, repoPath := newTestStoreWithRepo(t)
	defer store.Close()

	_, err := createCommit(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranch(ctx, repoPath, "feature/default", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "feature/default")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	_, err = createCommit(ctx, repoPath, "Work", "feature.txt", "work")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}
	err = mergeBranch(ctx, repoPath, "feature/default", "Merge default")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	task, _ := store.CreateTask("testproj", "Default Target", "B", "D", "", "")
	store.UpdateTaskBranch(task.ID, "feature/default")
	store.UpdateTaskStatus(task.ID, "implemented")

	results, err := grade.GradeTasks(ctx, store, "testproj", []string{strconv.FormatInt(task.ID, 10)}, "", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 1 || !results[0].Merged {
		t.Errorf("default target (integration=develop, fallback=master) should work")
	}
}

func TestGradeTargetSelectionExplicitBranch(t *testing.T) {
	ctx := context.Background()
	store, _, repoPath := newTestStoreWithRepo(t)
	defer store.Close()

	_, err := createCommit(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranch(ctx, repoPath, "custom-base", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "custom-base")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	_, err = createCommit(ctx, repoPath, "Custom base commit", "custom.txt", "custom")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}

	err = createBranch(ctx, repoPath, "feature/explicit", "custom-base")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "feature/explicit")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	_, err = createCommit(ctx, repoPath, "Feature work", "feature.txt", "work")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "custom-base")
	if err != nil {
		t.Fatalf("checkout custom-base: %v", err)
	}
	err = mergeBranch(ctx, repoPath, "feature/explicit", "Merge explicit")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	err = checkoutBranch(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}

	task, _ := store.CreateTask("testproj", "Explicit Target", "B", "D", "", "")
	store.UpdateTaskBranch(task.ID, "feature/explicit")
	store.UpdateTaskStatus(task.ID, "implemented")

	results, err := grade.GradeTasks(ctx, store, "testproj", []string{strconv.FormatInt(task.ID, 10)}, "custom-base", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 1 || !results[0].Merged {
		t.Errorf("explicit base target should work")
	}
}

func TestGradeAutoDetectDefault(t *testing.T) {
	ctx := context.Background()
	store, _, repoPath := newTestStoreWithRepo(t)
	defer store.Close()

	_, err := createCommit(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranch(ctx, repoPath, "feature/autodetect", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "feature/autodetect")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	_, err = createCommit(ctx, repoPath, "Work", "feature.txt", "work")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}
	err = mergeBranch(ctx, repoPath, "feature/autodetect", "Merge autodetect")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	task, _ := store.CreateTask("testproj", "Auto Detect", "B", "D", "", "")
	store.UpdateTaskBranch(task.ID, "feature/autodetect")
	store.UpdateTaskStatus(task.ID, "implemented")

	results, err := grade.GradeTasks(ctx, store, "testproj", []string{strconv.FormatInt(task.ID, 10)}, "", "develop", "master", true)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 1 || !results[0].Merged {
		t.Errorf("auto-detect target should work")
	}
}

func TestGradeNoRepoRegistered(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	store.RegisterProject("nonrepo", "")

	task, _ := store.CreateTask("nonrepo", "Task", "B", "D", "", "")
	store.UpdateTaskStatus(task.ID, "implemented")

	_, err = grade.GradeTasks(ctx, store, "nonrepo", []string{strconv.FormatInt(task.ID, 10)}, "", "develop", "master", false)
	if err == nil {
		t.Fatal("expected error for non-repo project")
	}
	if !strings.Contains(err.Error(), "no repo registered for project") {
		t.Errorf("wrong error: %v", err)
	}
}

func TestGradeStateCommandsWorkOnNonRepo(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	store.RegisterProject("nonrepo", "")

	task, _ := store.CreateTask("nonrepo", "Task", "B", "D", "", "")
	err = store.UpdateTaskStatus(task.ID, "implemented")
	if err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	task, _ = store.GetTaskByID(task.ID)
	if task.Status != "implemented" {
		t.Errorf("state command should work on non-repo project")
	}
}

func TestGraderNoBranch(t *testing.T) {
	ctx := context.Background()

	grader := grade.NewGrader("/nonexistent/repo", "master")
	result, err := grader.GradeTask(ctx, &lstore.Task{ID: 1, Slug: "unbound-task", Branch: ""})
	if err != nil {
		t.Fatalf("GradeTask: %v", err)
	}
	if result.Merged {
		t.Error("expected merged=false for task without branch")
	}
	if result.Message != "no branch bound" {
		t.Errorf("message: got %q, want %q", result.Message, "no branch bound")
	}
	if result.TaskID != 1 || result.TaskSlug != "unbound-task" {
		t.Errorf("result task identity: got %d/%q", result.TaskID, result.TaskSlug)
	}
	if result.Branch != "" {
		t.Errorf("branch: got %q, want empty", result.Branch)
	}
}

func TestGraderBranchNotFound(t *testing.T) {
	ctx := context.Background()

	notARepo := t.TempDir()
	grader := grade.NewGrader(notARepo, "master")
	result, err := grader.GradeTask(ctx, &lstore.Task{ID: 2, Slug: "missing-branch-task", Branch: "missing"})
	if err != nil {
		t.Fatalf("GradeTask: %v", err)
	}
	if result.Merged {
		t.Error("expected merged=false for missing branch")
	}
	if !strings.Contains(result.Message, "branch not found: missing") {
		t.Errorf("message: got %q, want branch not found", result.Message)
	}
}

// TestGradeDanglingBranchReachableCommitHashMerges pins the wings stuck-task
// scenario: the bound branch was swept after the work landed, but the stored
// commit hash is reachable from the repo's default branch, so grade stamps
// merged through the hash fallback.
func TestGradeDanglingBranchReachableCommitHashMerges(t *testing.T) {
	ctx := context.Background()
	store, _, repoPath := newTestStoreWithRepo(t)
	defer store.Close()

	_, err := createCommit(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranch(ctx, repoPath, "feat/landed", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "feat/landed")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	landedHash, err := createCommit(ctx, repoPath, "Feature work", "feature.txt", "feature content")
	if err != nil {
		t.Fatalf("feature commit: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}
	err = mergeBranch(ctx, repoPath, "feat/landed", "Merge feat/landed")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	err = deleteBranch(ctx, repoPath, "feat/landed")
	if err != nil {
		t.Fatalf("delete branch: %v", err)
	}

	task, err := store.CreateTask("testproj", "Dangling Branch Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := store.UpdateTaskBranch(task.ID, "feat/landed"); err != nil {
		t.Fatalf("UpdateTaskBranch: %v", err)
	}
	if err := store.UpdateTaskCommit(task.ID, landedHash); err != nil {
		t.Fatalf("UpdateTaskCommit: %v", err)
	}
	if err := store.UpdateTaskStatus(task.ID, "implemented"); err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	results, err := grade.GradeTasks(ctx, store, "testproj", []string{strconv.FormatInt(task.ID, 10)}, "", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	result := results[0]
	if !result.Merged {
		t.Errorf("expected merged=true for reachable commit hash, got false (message %q)", result.Message)
	}
	if !strings.Contains(result.Message, "reachable from") {
		t.Errorf("message: got %q, want commit-reachability wording", result.Message)
	}
	if result.CommitHash != landedHash {
		t.Errorf("result commit hash: got %q, want %q", result.CommitHash, landedHash)
	}
	if result.TipSHA != landedHash {
		t.Errorf("result tip sha: got %q, want %q", result.TipSHA, landedHash)
	}

	updated, err := store.GetTaskByID(task.ID)
	if err != nil {
		t.Fatalf("GetTaskByID: %v", err)
	}
	if updated.Status != "merged" {
		t.Errorf("task status: got %q, want merged", updated.Status)
	}
}

// TestGradeResolvableBranchTakesPrecedenceOverHash pins the verification
// order: when the bound branch resolves, the branch path produces the verdict
// and the stored hash is not consulted (branch-path message is exactly
// "merged", not the commit-reachability wording).
func TestGradeResolvableBranchTakesPrecedenceOverHash(t *testing.T) {
	ctx := context.Background()
	store, _, repoPath := newTestStoreWithRepo(t)
	defer store.Close()

	_, err := createCommit(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranch(ctx, repoPath, "feature/live", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "feature/live")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	tipHash, err := createCommit(ctx, repoPath, "Feature work", "feature.txt", "feature content")
	if err != nil {
		t.Fatalf("feature commit: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}
	err = mergeBranch(ctx, repoPath, "feature/live", "Merge feature/live")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	task, err := store.CreateTask("testproj", "Live Branch Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := store.UpdateTaskBranch(task.ID, "feature/live"); err != nil {
		t.Fatalf("UpdateTaskBranch: %v", err)
	}
	if err := store.UpdateTaskCommit(task.ID, tipHash); err != nil {
		t.Fatalf("UpdateTaskCommit: %v", err)
	}
	if err := store.UpdateTaskStatus(task.ID, "implemented"); err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	results, err := grade.GradeTasks(ctx, store, "testproj", []string{strconv.FormatInt(task.ID, 10)}, "", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if !results[0].Merged {
		t.Errorf("expected merged=true, got false (message %q)", results[0].Message)
	}
	if results[0].Message != "merged" {
		t.Errorf("message: got %q, want branch-path %q (hash fallback must not hijack a resolvable branch)", results[0].Message, "merged")
	}
	if results[0].TipSHA != tipHash {
		t.Errorf("tip sha: got %q, want branch tip %q", results[0].TipSHA, tipHash)
	}
}

// TestGradeResolvableBranchUnmergedIgnoresHash pins the other side of the
// verification order: a resolvable-but-unmerged branch verdicts from the
// branch path even when a hash is stored — the hash fallback must not rescue
// an unmerged task.
func TestGradeResolvableBranchUnmergedIgnoresHash(t *testing.T) {
	ctx := context.Background()
	store, _, repoPath := newTestStoreWithRepo(t)
	defer store.Close()

	_, err := createCommit(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranch(ctx, repoPath, "feature/unmerged", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "feature/unmerged")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	tipHash, err := createCommit(ctx, repoPath, "Feature work", "feature.txt", "feature content")
	if err != nil {
		t.Fatalf("feature commit: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}

	task, err := store.CreateTask("testproj", "Unmerged Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := store.UpdateTaskBranch(task.ID, "feature/unmerged"); err != nil {
		t.Fatalf("UpdateTaskBranch: %v", err)
	}
	if err := store.UpdateTaskCommit(task.ID, tipHash); err != nil {
		t.Fatalf("UpdateTaskCommit: %v", err)
	}
	if err := store.UpdateTaskStatus(task.ID, "implemented"); err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	results, err := grade.GradeTasks(ctx, store, "testproj", []string{strconv.FormatInt(task.ID, 10)}, "", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Merged {
		t.Errorf("expected merged=false, got true")
	}
	if results[0].Message != "not merged" {
		t.Errorf("message: got %q, want branch-path %q (commit fallback must not run for a resolvable branch)", results[0].Message, "not merged")
	}

	updated, err := store.GetTaskByID(task.ID)
	if err != nil {
		t.Fatalf("GetTaskByID: %v", err)
	}
	if updated.Status != "implemented" {
		t.Errorf("task status: got %q, want implemented (unchanged)", updated.Status)
	}
}

// TestGradeUnknownCommitHashNotVerified pins the not-verified face of the
// fallback: a hash naming no object in the repo reports as such and leaves
// the task open.
func TestGradeUnknownCommitHashNotVerified(t *testing.T) {
	ctx := context.Background()
	store, _, repoPath := newTestStoreWithRepo(t)
	defer store.Close()

	_, err := createCommit(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	task, err := store.CreateTask("testproj", "Unknown Hash Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := store.UpdateTaskCommit(task.ID, strings.Repeat("d", 40)); err != nil {
		t.Fatalf("UpdateTaskCommit: %v", err)
	}
	if err := store.UpdateTaskStatus(task.ID, "implemented"); err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	results, err := grade.GradeTasks(ctx, store, "testproj", []string{strconv.FormatInt(task.ID, 10)}, "", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Merged {
		t.Errorf("expected merged=false for unknown hash, got true")
	}
	if !strings.Contains(results[0].Message, "commit hash not found in repo") {
		t.Errorf("message: got %q, want not-verified wording", results[0].Message)
	}

	updated, err := store.GetTaskByID(task.ID)
	if err != nil {
		t.Fatalf("GetTaskByID: %v", err)
	}
	if updated.Status != "implemented" {
		t.Errorf("task status: got %q, want implemented (unchanged)", updated.Status)
	}
}

// TestGradeHashOnlyTaskSweptAndMerged pins the widened eligibility filter:
// a bare sweep picks up an open task that has only a stored commit hash (no
// branch) and stamps it merged, while a task with neither branch nor hash is
// skipped entirely.
func TestGradeHashOnlyTaskSweptAndMerged(t *testing.T) {
	ctx := context.Background()
	store, _, repoPath := newTestStoreWithRepo(t)
	defer store.Close()

	_, err := createCommit(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}
	landedHash, err := createCommit(ctx, repoPath, "Landed directly", "landed.txt", "landed")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	hashOnly, err := store.CreateTask("testproj", "Hash Only Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask hash-only: %v", err)
	}
	if err := store.UpdateTaskCommit(hashOnly.ID, landedHash); err != nil {
		t.Fatalf("UpdateTaskCommit: %v", err)
	}
	if err := store.UpdateTaskStatus(hashOnly.ID, "implemented"); err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	bare, err := store.CreateTask("testproj", "Bare Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask bare: %v", err)
	}

	// Bare sweep: no task refs, every eligible open task of the project.
	results, err := grade.GradeTasks(ctx, store, "testproj", nil, "", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result (bare task with neither branch nor hash must be skipped), got %d: %+v", len(results), results)
	}
	if results[0].TaskID != hashOnly.ID {
		t.Errorf("result task: got id %d, want %d", results[0].TaskID, hashOnly.ID)
	}
	if !results[0].Merged {
		t.Errorf("expected merged=true for hash-only task, got false (message %q)", results[0].Message)
	}

	updated, err := store.GetTaskByID(hashOnly.ID)
	if err != nil {
		t.Fatalf("GetTaskByID hash-only: %v", err)
	}
	if updated.Status != "merged" {
		t.Errorf("hash-only task status: got %q, want merged", updated.Status)
	}
	bareTask, err := store.GetTaskByID(bare.ID)
	if err != nil {
		t.Fatalf("GetTaskByID bare: %v", err)
	}
	if bareTask.Status != "filed" {
		t.Errorf("bare task status: got %q, want filed (sweep must not touch skipped tasks)", bareTask.Status)
	}
}

// TestGradeSquashedHashWithDanglingBranchStaysOpen pins the accepted
// limitation: a squash landing produces a new commit, so the original
// branch-tip hash (dangling branch, object still present) is not reachable
// from the default branch and the task stays open for a manual state change.
func TestGradeSquashedHashWithDanglingBranchStaysOpen(t *testing.T) {
	ctx := context.Background()
	store, _, repoPath := newTestStoreWithRepo(t)
	defer store.Close()

	_, err := createCommit(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranch(ctx, repoPath, "feat/squashed", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "feat/squashed")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	squashedHash, err := createCommit(ctx, repoPath, "Feature work", "feature.txt", "feature content")
	if err != nil {
		t.Fatalf("feature commit: %v", err)
	}
	err = checkoutBranch(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}
	err = squashMergeBranch(ctx, repoPath, "feat/squashed", "Squash feat/squashed")
	if err != nil {
		t.Fatalf("squash merge: %v", err)
	}
	err = deleteBranch(ctx, repoPath, "feat/squashed")
	if err != nil {
		t.Fatalf("delete branch: %v", err)
	}

	task, err := store.CreateTask("testproj", "Squashed Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := store.UpdateTaskBranch(task.ID, "feat/squashed"); err != nil {
		t.Fatalf("UpdateTaskBranch: %v", err)
	}
	if err := store.UpdateTaskCommit(task.ID, squashedHash); err != nil {
		t.Fatalf("UpdateTaskCommit: %v", err)
	}
	if err := store.UpdateTaskStatus(task.ID, "implemented"); err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	results, err := grade.GradeTasks(ctx, store, "testproj", []string{strconv.FormatInt(task.ID, 10)}, "", "develop", "master", false)
	if err != nil {
		t.Fatalf("GradeTasks: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Merged {
		t.Errorf("expected merged=false for a squashed-away hash, got true")
	}
	if !strings.Contains(results[0].Message, "not reachable") {
		t.Errorf("message: got %q, want not-reachable wording", results[0].Message)
	}

	updated, err := store.GetTaskByID(task.ID)
	if err != nil {
		t.Fatalf("GetTaskByID: %v", err)
	}
	if updated.Status != "implemented" {
		t.Errorf("task status: got %q, want implemented (unchanged, manual state change owed)", updated.Status)
	}
}
