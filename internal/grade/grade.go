package grade

import (
	"context"
	"fmt"
	"strings"

	"github.com/daedalus-garage/labyrinth/internal/git"
	"github.com/daedalus-garage/labyrinth/internal/store"
)

type GradeResult struct {
	TaskID     int64
	TaskSlug   string
	Branch     string
	CommitHash string
	Merged     bool
	Message    string
	TipSHA     string
	BaseSHA    string
}

type Grader struct {
	repo string
	base string
	memo map[string]bool
}

func NewGrader(repo, base string) *Grader {
	return &Grader{
		repo: repo,
		base: base,
		memo: make(map[string]bool),
	}
}

func (g *Grader) GradeTask(ctx context.Context, task *store.Task) (GradeResult, error) {
	result := GradeResult{
		TaskID:     task.ID,
		TaskSlug:   task.Slug,
		Branch:     task.Branch,
		CommitHash: task.CommitHash,
	}
	if task.Branch == "" {
		if task.CommitHash == "" {
			result.Message = "no branch bound"
			return result, nil
		}
		return g.gradeByCommit(ctx, task.CommitHash, result)
	}
	tipSHA, err := git.RevParse(ctx, g.repo, "refs/heads/"+task.Branch)
	if err != nil {
		if task.CommitHash != "" {
			// Dangling bound branch (swept, renamed): the stored commit hash
			// is the merge evidence instead.
			return g.gradeByCommit(ctx, task.CommitHash, result)
		}
		result.Message = fmt.Sprintf("branch not found: %s", task.Branch)
		return result, nil
	}
	result.TipSHA = tipSHA
	baseSHA, err := git.RevParse(ctx, g.repo, g.base)
	if err != nil {
		result.Message = fmt.Sprintf("base branch not found: %s", g.base)
		return result, nil
	}
	result.BaseSHA = baseSHA
	merged, err := g.isMerged(ctx, tipSHA, baseSHA, task.Branch)
	if err != nil {
		return result, err
	}
	result.Merged = merged
	if merged {
		result.Message = "merged"
	} else {
		result.Message = "not merged"
	}
	return result, nil
}

// gradeByCommit verifies a task from its stored commit hash: the hash must
// name an object in the repo and be reachable from the repo's default branch.
// An unknown hash reports not-verified and leaves the verdict unset. Squash
// landings are invisible here (the squashed commit is a new object); those
// still need the resolvable-branch path or a manual state change.
func (g *Grader) gradeByCommit(ctx context.Context, commitHash string, result GradeResult) (GradeResult, error) {
	sha, err := git.RevParseCommit(ctx, g.repo, commitHash)
	if err != nil {
		result.Message = fmt.Sprintf("commit hash not found in repo: %s", commitHash)
		return result, nil
	}
	result.TipSHA = sha
	defBranch, err := git.GetDefaultBranch(ctx, g.repo)
	if err != nil {
		// Soft per-task report: one unresolvable default branch must not
		// abort the rest of the sweep.
		result.Message = err.Error()
		return result, nil
	}
	if _, err := git.RevParse(ctx, g.repo, defBranch); err != nil {
		// origin/HEAD can name a branch with no resolvable local ref;
		// merge-base would exit 128 on the bare name, so soft per-task
		// report here too instead of aborting the sweep.
		result.Message = fmt.Sprintf("base branch not found: %s", defBranch)
		return result, nil
	}
	reachable, err := git.MergeBaseIsAncestor(ctx, g.repo, sha, defBranch)
	if err != nil {
		return result, err
	}
	if reachable {
		result.Merged = true
		result.Message = fmt.Sprintf("merged: commit %s reachable from %s", shortSHA(sha), defBranch)
	} else {
		result.Message = fmt.Sprintf("not merged: commit %s not reachable from %s", shortSHA(sha), defBranch)
	}
	return result, nil
}

func shortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

func (g *Grader) isMerged(ctx context.Context, tipSHA, baseSHA, taskBranch string) (bool, error) {
	if cached, ok := g.memo[tipSHA]; ok {
		return cached, nil
	}

	isAncestor, err := git.MergeBaseIsAncestor(ctx, g.repo, tipSHA, baseSHA)
	if err != nil {
		return false, err
	}
	if isAncestor {
		g.memo[tipSHA] = true
		return true, nil
	}

	paths, err := git.DiffNameOnly(ctx, g.repo, baseSHA, tipSHA)
	if err != nil {
		return false, err
	}
	if len(paths) == 0 {
		g.memo[tipSHA] = true
		return true, nil
	}

	for _, path := range paths {
		absorbed, err := g.pathAbsorbed(ctx, tipSHA, baseSHA, path)
		if err != nil {
			return false, err
		}
		if !absorbed {
			contained, err := g.isContainedInOtherBranch(ctx, tipSHA, taskBranch)
			if err != nil {
				return false, err
			}
			if contained {
				g.memo[tipSHA] = true
				return true, nil
			}
			g.memo[tipSHA] = false
			return false, nil
		}
	}

	g.memo[tipSHA] = true
	return true, nil
}

func (g *Grader) isContainedInOtherBranch(ctx context.Context, tipSHA, taskBranch string) (bool, error) {
	branches, err := git.GetBranchesContaining(ctx, g.repo, tipSHA)
	if err != nil {
		return false, err
	}
	for _, branch := range branches {
		if branch != "" && branch != "refs/heads/"+taskBranch {
			return true, nil
		}
	}
	return false, nil
}

func (g *Grader) pathAbsorbed(ctx context.Context, tipSHA, baseSHA, path string) (bool, error) {
	tipBlob, err := git.ShowBlob(ctx, g.repo, tipSHA, path)
	if err != nil {
		if git.ExitCode(err) == 128 {
			_, err := git.ShowBlob(ctx, g.repo, baseSHA, path)
			if err != nil && git.ExitCode(err) == 128 {
				return true, nil
			}
			return false, nil
		}
		return false, err
	}

	baseBlob, err := git.ShowBlob(ctx, g.repo, baseSHA, path)
	if err != nil {
		if git.ExitCode(err) == 128 {
			return false, nil
		}
		return false, err
	}

	if tipBlob == baseBlob {
		return true, nil
	}

	mergeBase, err := git.MergeBase(ctx, g.repo, tipSHA, baseSHA)
	if err != nil {
		return false, err
	}
	if mergeBase == "" {
		return g.findObjectAbsorbed(ctx, tipSHA, baseSHA, path)
	}

	forkBlob, err := git.ShowBlob(ctx, g.repo, mergeBase, path)
	if err != nil {
		if git.ExitCode(err) == 128 {
			return g.findObjectAbsorbed(ctx, tipSHA, baseSHA, path)
		}
		return false, err
	}

	if forkBlob == baseBlob {
		return g.findObjectAbsorbed(ctx, tipSHA, baseSHA, path)
	}

	mergedContent, err := git.MergeFile(ctx, g.repo, forkBlob, tipBlob, baseBlob)
	if err != nil {
		return g.findObjectAbsorbed(ctx, tipSHA, baseSHA, path)
	}
	if mergedContent == baseBlob {
		return true, nil
	}

	return g.findObjectAbsorbed(ctx, tipSHA, baseSHA, path)
}

func (g *Grader) findObjectAbsorbed(ctx context.Context, tipSHA, baseSHA, path string) (bool, error) {
	commits, err := git.LogFindObject(ctx, g.repo, tipSHA, baseSHA, path)
	if err != nil {
		return false, err
	}
	for _, commit := range commits {
		commit = strings.TrimSpace(commit)
		if commit != "" {
			isAncestor, err := git.MergeBaseIsAncestor(ctx, g.repo, commit, baseSHA)
			if err != nil {
				continue
			}
			if isAncestor {
				return true, nil
			}
		}
	}
	return false, nil
}

func GradeTasks(ctx context.Context, st *store.Store, project string, taskRefs []string, base, integration, baseline string, useDefault bool) ([]GradeResult, error) {
	repoPath, err := st.GetProjectRepoPath(project)
	if err != nil {
		return nil, err
	}

	var baseRef string
	if useDefault {
		b, err := git.GetDefaultBranch(ctx, repoPath)
		if err != nil {
			return nil, err
		}
		baseRef = b
	} else if base != "" {
		baseRef = base
	} else {
		baseRef = integration
		_, err := git.RevParse(ctx, repoPath, baseRef)
		if err != nil {
			baseRef = baseline
		}
	}

	var tasks []*store.Task
	if len(taskRefs) == 0 {
		tasks, err = st.ListTasks(project, "", "", false)
		if err != nil {
			return nil, err
		}
		tasks = filterTasksForGrading(tasks)
	} else {
		for _, ref := range taskRefs {
			t, err := st.ResolveTaskRef(project, ref)
			if err != nil {
				return nil, err
			}
			if t.Status == "filed" || t.Status == "started" || t.Status == "implemented" {
				tasks = append(tasks, t)
			}
		}
	}

	grader := NewGrader(repoPath, baseRef)
	var results []GradeResult
	for _, task := range tasks {
		result, err := grader.GradeTask(ctx, task)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
		if result.Merged {
			if err := st.UpdateTaskStatus(task.ID, "merged"); err != nil {
				return nil, err
			}
		}
	}
	return results, nil
}

func filterTasksForGrading(tasks []*store.Task) []*store.Task {
	var filtered []*store.Task
	for _, t := range tasks {
		open := t.Status == "filed" || t.Status == "started" || t.Status == "implemented"
		// Eligible when there is anything to verify: a bound branch or a
		// stored commit hash.
		if open && (t.Branch != "" || t.CommitHash != "") {
			filtered = append(filtered, t)
		}
	}
	return filtered
}
