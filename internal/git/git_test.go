package git_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daedalus-garage/labyrinth/internal/git"
)

func TestForEachRef(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	repoPath := filepath.Join(tmpDir, "repo")

	err := initGitRepoForGitTest(repoPath)
	if err != nil {
		t.Fatalf("initGitRepo: %v", err)
	}

	err = createBranchForGitTest(ctx, repoPath, "feature/test", "master")
	if err != nil {
		t.Fatalf("createBranch: %v", err)
	}

	err = createBranchForGitTest(ctx, repoPath, "feature/another", "master")
	if err != nil {
		t.Fatalf("createBranch: %v", err)
	}

	refs, err := git.ForEachRef(ctx, repoPath)
	if err != nil {
		t.Fatalf("ForEachRef: %v", err)
	}

	if len(refs) < 3 {
		t.Errorf("expected at least 3 refs (master, feature/test, feature/another), got %d", len(refs))
	}

	found := map[string]bool{}
	for _, ref := range refs {
		found[ref.Name] = true
	}
	if !found["master"] {
		t.Error("master branch not found")
	}
	if !found["feature/test"] {
		t.Error("feature/test branch not found")
	}
	if !found["feature/another"] {
		t.Error("feature/another branch not found")
	}
}

func TestForEachRefEmptyRepo(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	repoPath := filepath.Join(tmpDir, "repo")

	err := os.MkdirAll(repoPath, 0o755)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	ctx = context.Background()
	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@example.com"},
		{"git", "config", "user.name", "Test User"},
	}
	for _, args := range cmds {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = repoPath
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", strings.Join(args, " "), err, string(out))
		}
	}

	refs, err := git.ForEachRef(ctx, repoPath)
	if err != nil {
		t.Fatalf("ForEachRef: %v", err)
	}

	if len(refs) != 0 {
		t.Errorf("expected 0 refs in empty repo, got %d", len(refs))
	}
}

func TestGetBranchesContaining(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	repoPath := filepath.Join(tmpDir, "repo")

	err := initGitRepoForGitTest(repoPath)
	if err != nil {
		t.Fatalf("initGitRepo: %v", err)
	}

	err = createBranchForGitTest(ctx, repoPath, "feature/contained", "master")
	if err != nil {
		t.Fatalf("createBranch: %v", err)
	}

	err = checkoutBranchForGitTest(ctx, repoPath, "feature/contained")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	tipSHA, err := createCommitForGitTest(ctx, repoPath, "Work", "feature.txt", "work")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}

	err = checkoutBranchForGitTest(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}

	branches, err := git.GetBranchesContaining(ctx, repoPath, tipSHA)
	if err != nil {
		t.Fatalf("GetBranchesContaining: %v", err)
	}
	if len(branches) != 1 || branches[0] != "refs/heads/feature/contained" {
		t.Errorf("before merge expected only refs/heads/feature/contained, got %v", branches)
	}

	err = mergeBranchForGitTest(ctx, repoPath, "feature/contained", "Merge contained")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	branches, err = git.GetBranchesContaining(ctx, repoPath, tipSHA)
	if err != nil {
		t.Fatalf("GetBranchesContaining: %v", err)
	}
	found := map[string]bool{}
	for _, b := range branches {
		found[b] = true
	}
	if len(branches) != 2 || !found["refs/heads/master"] || !found["refs/heads/feature/contained"] {
		t.Errorf("after merge expected refs/heads/master and refs/heads/feature/contained, got %v", branches)
	}
}

func TestMergeBaseIsAncestor(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	repoPath := filepath.Join(tmpDir, "repo")

	err := initGitRepoForGitTest(repoPath)
	if err != nil {
		t.Fatalf("initGitRepo: %v", err)
	}

	baseSHA, err := git.RevParse(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("RevParse master: %v", err)
	}

	err = createBranchForGitTest(ctx, repoPath, "feature/ancestor", "master")
	if err != nil {
		t.Fatalf("createBranch: %v", err)
	}

	err = checkoutBranchForGitTest(ctx, repoPath, "feature/ancestor")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	_, err = createCommitForGitTest(ctx, repoPath, "Work", "feature.txt", "work")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}

	tipSHA, err := git.RevParse(ctx, repoPath, "feature/ancestor")
	if err != nil {
		t.Fatalf("RevParse tip: %v", err)
	}

	isAncestor, err := git.MergeBaseIsAncestor(ctx, repoPath, baseSHA, tipSHA)
	if err != nil {
		t.Fatalf("MergeBaseIsAncestor: %v", err)
	}
	if !isAncestor {
		t.Error("base should be ancestor of tip")
	}

	isAncestor, err = git.MergeBaseIsAncestor(ctx, repoPath, tipSHA, baseSHA)
	if err != nil {
		t.Fatalf("MergeBaseIsAncestor reverse: %v", err)
	}
	if isAncestor {
		t.Error("tip should not be ancestor of base")
	}
}

func TestDiffNameOnly(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	repoPath := filepath.Join(tmpDir, "repo")

	err := initGitRepoForGitTest(repoPath)
	if err != nil {
		t.Fatalf("initGitRepo: %v", err)
	}

	baseSHA, err := git.RevParse(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("RevParse master: %v", err)
	}

	err = createBranchForGitTest(ctx, repoPath, "feature/diff", "master")
	if err != nil {
		t.Fatalf("createBranch: %v", err)
	}

	err = checkoutBranchForGitTest(ctx, repoPath, "feature/diff")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	_, err = createCommitForGitTest(ctx, repoPath, "Work", "newfile.txt", "content")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}

	tipSHA, err := git.RevParse(ctx, repoPath, "feature/diff")
	if err != nil {
		t.Fatalf("RevParse tip: %v", err)
	}

	paths, err := git.DiffNameOnly(ctx, repoPath, baseSHA, tipSHA)
	if err != nil {
		t.Fatalf("DiffNameOnly: %v", err)
	}

	found := false
	for _, p := range paths {
		if p == "newfile.txt" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("newfile.txt not in diff paths: %v", paths)
	}
}

func TestShowBlob(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	repoPath := filepath.Join(tmpDir, "repo")

	err := initGitRepoForGitTest(repoPath)
	if err != nil {
		t.Fatalf("initGitRepo: %v", err)
	}

	err = checkoutBranchForGitTest(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	_, err = createCommitForGitTest(ctx, repoPath, "Add file", "test.txt", "hello world")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}

	blob, err := git.ShowBlob(ctx, repoPath, "master", "test.txt")
	if err != nil {
		t.Fatalf("ShowBlob: %v", err)
	}
	if blob != "hello world" {
		t.Errorf("blob content: got %q, want %q", blob, "hello world")
	}
}

func TestRevParse(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	repoPath := filepath.Join(tmpDir, "repo")

	err := initGitRepoForGitTest(repoPath)
	if err != nil {
		t.Fatalf("initGitRepo: %v", err)
	}

	sha, err := git.RevParse(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("RevParse: %v", err)
	}
	if len(sha) != 40 {
		t.Errorf("SHA length: got %d, want 40", len(sha))
	}
}

func TestGetDefaultBranch(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	repoPath := filepath.Join(tmpDir, "repo")

	err := initGitRepoForGitTest(repoPath)
	if err != nil {
		t.Fatalf("initGitRepo: %v", err)
	}

	branch, err := git.GetDefaultBranch(ctx, repoPath)
	if err != nil {
		t.Fatalf("GetDefaultBranch: %v", err)
	}
	if branch != "master" {
		t.Errorf("default branch: got %q, want %q", branch, "master")
	}
}

func TestBranchExists(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	repoPath := filepath.Join(tmpDir, "repo")

	err := initGitRepoForGitTest(repoPath)
	if err != nil {
		t.Fatalf("initGitRepo: %v", err)
	}

	exists, err := git.BranchExists(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("BranchExists: %v", err)
	}
	if !exists {
		t.Error("master should exist")
	}

	exists, err = git.BranchExists(ctx, repoPath, "nonexistent")
	if err != nil {
		t.Fatalf("BranchExists: %v", err)
	}
	if exists {
		t.Error("nonexistent should not exist")
	}
}

func initGitRepoForGitTest(repoPath string) error {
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

func createCommitForGitTest(ctx context.Context, repoPath, message, fileName, content string) (string, error) {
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

func createBranchForGitTest(ctx context.Context, repoPath, branchName, startPoint string) error {
	cmd := exec.CommandContext(ctx, "git", "branch", branchName, startPoint)
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git branch: %w: %s", err, string(out))
	}
	return nil
}

func checkoutBranchForGitTest(ctx context.Context, repoPath, branchName string) error {
	cmd := exec.CommandContext(ctx, "git", "checkout", branchName)
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git checkout: %w: %s", err, string(out))
	}
	return nil
}

func mergeBranchForGitTest(ctx context.Context, repoPath, branchName, message string) error {
	cmd := exec.CommandContext(ctx, "git", "merge", "--no-ff", branchName, "-m", message)
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git merge: %w: %s", err, string(out))
	}
	return nil
}

func TestMergeBase(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	repoPath := filepath.Join(tmpDir, "repo")

	err := initGitRepoForGitTest(repoPath)
	if err != nil {
		t.Fatalf("initGitRepo: %v", err)
	}

	if err := createBranchForGitTest(ctx, repoPath, "feature/base", "master"); err != nil {
		t.Fatalf("createBranch: %v", err)
	}
	if err := checkoutBranchForGitTest(ctx, repoPath, "feature/base"); err != nil {
		t.Fatalf("checkout: %v", err)
	}
	if _, err := createCommitForGitTest(ctx, repoPath, "Work", "feature.txt", "work"); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := checkoutBranchForGitTest(ctx, repoPath, "master"); err != nil {
		t.Fatalf("checkout master: %v", err)
	}
	if _, err := createCommitForGitTest(ctx, repoPath, "Master work", "master.txt", "master"); err != nil {
		t.Fatalf("master commit: %v", err)
	}

	mb, err := git.MergeBase(ctx, repoPath, "feature/base", "master")
	if err != nil {
		t.Fatalf("MergeBase: %v", err)
	}
	if len(mb) != 40 {
		t.Errorf("merge-base SHA length: got %d, want 40", len(mb))
	}
	for _, ref := range []string{"feature/base", "master"} {
		isAncestor, err := git.MergeBaseIsAncestor(ctx, repoPath, mb, ref)
		if err != nil {
			t.Fatalf("MergeBaseIsAncestor(%s): %v", ref, err)
		}
		if !isAncestor {
			t.Errorf("merge base should be an ancestor of %s", ref)
		}
	}
}

func TestMergeFile(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	repoPath := filepath.Join(tmpDir, "repo")

	err := initGitRepoForGitTest(repoPath)
	if err != nil {
		t.Fatalf("initGitRepo: %v", err)
	}

	merged, err := git.MergeFile(ctx, repoPath, "a\nb\nc\n", "a\nbranch\nc\n", "a\nb\nc\n")
	if err != nil {
		t.Fatalf("MergeFile clean: %v", err)
	}
	if merged != "a\nbranch\nc\n" {
		t.Errorf("clean merge result: got %q, want %q", merged, "a\nbranch\nc\n")
	}

	_, err = git.MergeFile(ctx, repoPath, "x\n", "y\n", "z\n")
	if err == nil {
		t.Error("conflicting merge should fail")
	}
}

func TestExitCode(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	repoPath := filepath.Join(tmpDir, "repo")

	err := initGitRepoForGitTest(repoPath)
	if err != nil {
		t.Fatalf("initGitRepo: %v", err)
	}

	_, err = git.RevParse(ctx, repoPath, "refs/heads/nonexistent")
	if err == nil {
		t.Fatal("expected error for missing ref")
	}
	if got := git.ExitCode(err); got != 128 {
		t.Errorf("ExitCode for missing ref: got %d, want 128", got)
	}
	if got := git.ExitCode(nil); got != -1 {
		t.Errorf("ExitCode(nil): got %d, want -1", got)
	}
	if got := git.ExitCode(errors.New("boom")); got != -1 {
		t.Errorf("ExitCode(non-exit error): got %d, want -1", got)
	}
}
