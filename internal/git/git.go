package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func run(ctx context.Context, repoPath string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = repoPath
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, stderr.String())
	}
	return stdout.String(), nil
}

func ExitCode(err error) int {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}

func MergeBase(ctx context.Context, repoPath, a, b string) (string, error) {
	out, err := run(ctx, repoPath, "merge-base", a, b)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func RepoRoot() (string, error) {
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func ForEachRef(ctx context.Context, repoPath string) ([]RefInfo, error) {
	out, err := run(ctx, repoPath, "for-each-ref", "--format=%(refname)\t%(objectname)", "refs/heads/")
	if err != nil {
		return nil, err
	}
	if out == "" {
		return []RefInfo{}, nil
	}
	lines := strings.Split(out, "\n")
	var refs []RefInfo
	for _, line := range lines {
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) == 2 {
			refs = append(refs, RefInfo{Name: strings.TrimPrefix(parts[0], "refs/heads/"), SHA: parts[1]})
		}
	}
	return refs, nil
}

type RefInfo struct {
	Name string
	SHA  string
}

func MergeBaseIsAncestor(ctx context.Context, repoPath, ancestor, descendant string) (bool, error) {
	_, err := run(ctx, repoPath, "merge-base", "--is-ancestor", ancestor, descendant)
	if err != nil {
		if ExitCode(err) == 1 {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func DiffNameOnly(ctx context.Context, repoPath, base, tip string) ([]string, error) {
	out, err := run(ctx, repoPath, "-c", "core.quotePath=false", "diff", base+"..."+tip, "--name-only")
	if err != nil {
		return nil, err
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return []string{}, nil
	}
	return strings.Split(out, "\n"), nil
}

func ShowBlob(ctx context.Context, repoPath, ref, path string) (string, error) {
	return run(ctx, repoPath, "show", ref+":"+path)
}

func MergeFile(ctx context.Context, repoPath, baseContent, branchContent, targetContent string) (string, error) {
	baseFile, err := os.CreateTemp("", "merge-base-*.txt")
	if err != nil {
		return "", err
	}
	defer os.Remove(baseFile.Name())
	if _, err := baseFile.WriteString(baseContent); err != nil {
		baseFile.Close()
		return "", err
	}
	baseFile.Close()

	branchFile, err := os.CreateTemp("", "merge-branch-*.txt")
	if err != nil {
		return "", err
	}
	defer os.Remove(branchFile.Name())
	if _, err := branchFile.WriteString(branchContent); err != nil {
		branchFile.Close()
		return "", err
	}
	branchFile.Close()

	targetFile, err := os.CreateTemp("", "merge-target-*.txt")
	if err != nil {
		return "", err
	}
	defer os.Remove(targetFile.Name())
	if _, err := targetFile.WriteString(targetContent); err != nil {
		targetFile.Close()
		return "", err
	}
	targetFile.Close()

	return run(ctx, repoPath, "merge-file", "-p", targetFile.Name(), baseFile.Name(), branchFile.Name())
}

func LogFindObject(ctx context.Context, repoPath, tip, base, path string) ([]string, error) {
	blobSHA, err := RevParse(ctx, repoPath, tip+":"+path)
	if err != nil {
		return nil, err
	}
	out, err := run(ctx, repoPath, "log", "--find-object="+blobSHA, "--format=%H", base, "--", path)
	if err != nil {
		return nil, err
	}
	if out == "" {
		return []string{}, nil
	}
	return strings.Split(out, "\n"), nil
}

func RevParse(ctx context.Context, repoPath, ref string) (string, error) {
	out, err := run(ctx, repoPath, "rev-parse", ref)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// RevParseCommit resolves ref to a commit object, verifying it names an
// existing commit: bare rev-parse echoes unknown SHA-shaped input with a
// zero exit, so --verify plus the ^{commit} peel reject missing and
// non-commit objects alike.
func RevParseCommit(ctx context.Context, repoPath, ref string) (string, error) {
	out, err := run(ctx, repoPath, "rev-parse", "--verify", ref+"^{commit}")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func GetDefaultBranch(ctx context.Context, repoPath string) (string, error) {
	out, err := run(ctx, repoPath, "symbolic-ref", "refs/remotes/origin/HEAD")
	if err == nil {
		out = strings.TrimSpace(out)
		out = strings.TrimPrefix(out, "refs/remotes/")
		if idx := strings.Index(out, "/"); idx >= 0 {
			out = out[idx+1:]
		}
		return out, nil
	}
	out, err = run(ctx, repoPath, "rev-parse", "--verify", "refs/heads/master")
	if err == nil {
		return "master", nil
	}
	out, err = run(ctx, repoPath, "rev-parse", "--verify", "refs/heads/main")
	if err == nil {
		return "main", nil
	}
	return "", fmt.Errorf("no default branch found")
}

func BranchExists(ctx context.Context, repoPath, branch string) (bool, error) {
	_, err := run(ctx, repoPath, "rev-parse", "--verify", "refs/heads/"+branch)
	if err != nil {
		if ExitCode(err) == 128 {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func GetBranchesContaining(ctx context.Context, repoPath, commit string) ([]string, error) {
	out, err := run(ctx, repoPath, "for-each-ref", "--contains", commit, "--format=%(refname)", "refs/heads/")
	if err != nil {
		return nil, err
	}
	if out == "" {
		return []string{}, nil
	}
	lines := strings.Split(out, "\n")
	var branches []string
	for _, line := range lines {
		branch := strings.TrimSpace(line)
		if branch != "" {
			branches = append(branches, branch)
		}
	}
	return branches, nil
}
