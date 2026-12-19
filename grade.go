package labyrinth

import (
	"context"
	"fmt"
	"strings"
)

type GradeResult struct {
	TaskID   int64
	TaskSlug string
	Branch   string
	Merged   bool
	Message  string
	TipSHA   string
	BaseSHA  string
}

type Grader struct {
	store *Store
	repo  string
	base  string
	memo  map[string]bool
}

func NewGrader(store *Store, repo, base string) *Grader {
	return &Grader{
		store: store,
		repo:  repo,
		base:  base,
		memo:  make(map[string]bool),
	}
}

func (g *Grader) GradeTask(ctx context.Context, task *Task) (GradeResult, error) {
	result := GradeResult{
		TaskID:   task.ID,
		TaskSlug: task.Slug,
		Branch:   task.Branch,
	}
	if task.Branch == "" {
		result.Message = "no branch bound"
		return result, nil
	}
	tipSHA, err := RevParse(ctx, g.repo, "refs/heads/"+task.Branch)
	if err != nil {
		result.Message = fmt.Sprintf("branch not found: %s", task.Branch)
		return result, nil
	}
	result.TipSHA = tipSHA
	baseSHA, err := RevParse(ctx, g.repo, g.base)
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

func (g *Grader) isMerged(ctx context.Context, tipSHA, baseSHA, taskBranch string) (bool, error) {
	if cached, ok := g.memo[tipSHA]; ok {
		return cached, nil
	}

	isAncestor, err := MergeBaseIsAncestor(ctx, g.repo, tipSHA, baseSHA)
	if err != nil {
		return false, err
	}
	if isAncestor {
		g.memo[tipSHA] = true
		return true, nil
	}

	paths, err := DiffNameOnly(ctx, g.repo, baseSHA, tipSHA)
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
	branches, err := GetBranchesContaining(ctx, g.repo, tipSHA)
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
	tipBlob, err := ShowBlob(ctx, g.repo, tipSHA, path)
	if err != nil {
		if exitCode(err) == 128 {
			_, err := ShowBlob(ctx, g.repo, baseSHA, path)
			if err != nil && exitCode(err) == 128 {
				return true, nil
			}
			return false, nil
		}
		return false, err
	}

	baseBlob, err := ShowBlob(ctx, g.repo, baseSHA, path)
	if err != nil {
		if exitCode(err) == 128 {
			return false, nil
		}
		return false, err
	}

	if tipBlob == baseBlob {
		return true, nil
	}

	mergeBase, err := gitMergeBase(ctx, g.repo, tipSHA, baseSHA)
	if err != nil {
		return false, err
	}
	if mergeBase == "" {
		return g.findObjectAbsorbed(ctx, tipSHA, baseSHA, path)
	}

	forkBlob, err := ShowBlob(ctx, g.repo, mergeBase, path)
	if err != nil {
		if exitCode(err) == 128 {
			return g.findObjectAbsorbed(ctx, tipSHA, baseSHA, path)
		}
		return false, err
	}

	if forkBlob == baseBlob {
		return g.findObjectAbsorbed(ctx, tipSHA, baseSHA, path)
	}

	mergedContent, err := MergeFile(ctx, g.repo, forkBlob, tipBlob, baseBlob)
	if err != nil {
		return g.findObjectAbsorbed(ctx, tipSHA, baseSHA, path)
	}
	if mergedContent == baseBlob {
		return true, nil
	}

	return g.findObjectAbsorbed(ctx, tipSHA, baseSHA, path)
}

func (g *Grader) findObjectAbsorbed(ctx context.Context, tipSHA, baseSHA, path string) (bool, error) {
	commits, err := LogFindObject(ctx, g.repo, tipSHA, baseSHA, path)
	if err != nil {
		return false, err
	}
	for _, commit := range commits {
		commit = strings.TrimSpace(commit)
		if commit != "" {
			isAncestor, err := MergeBaseIsAncestor(ctx, g.repo, commit, baseSHA)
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

func gitMergeBase(ctx context.Context, repoPath, a, b string) (string, error) {
	out, err := git(ctx, repoPath, "merge-base", a, b)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func (s *Store) GradeTasks(ctx context.Context, project string, taskRefs []string, base, integration, baseline string, useDefault bool) ([]GradeResult, error) {
	repoPath, err := s.GetProjectRepoPath(project)
	if err != nil {
		return nil, err
	}

	var baseRef string
	if useDefault {
		b, err := GetDefaultBranch(ctx, repoPath)
		if err != nil {
			return nil, err
		}
		baseRef = b
	} else if base != "" {
		baseRef = base
	} else {
		baseRef = integration
		_, err := RevParse(ctx, repoPath, baseRef)
		if err != nil {
			baseRef = baseline
		}
	}

	var tasks []*Task
	if len(taskRefs) == 0 {
		tasks, err = s.ListTasks(project, "", "")
		if err != nil {
			return nil, err
		}
		tasks = filterTasksForGrading(tasks)
	} else {
		for _, ref := range taskRefs {
			t, err := s.ResolveTaskRef(project, ref)
			if err != nil {
				return nil, err
			}
			if t.Status == "filed" || t.Status == "implemented" {
				tasks = append(tasks, t)
			}
		}
	}

	grader := NewGrader(s, repoPath, baseRef)
	var results []GradeResult
	for _, task := range tasks {
		result, err := grader.GradeTask(ctx, task)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
		if result.Merged {
			if err := s.UpdateTaskStatus(task.ID, "merged"); err != nil {
				return nil, err
			}
		}
	}
	return results, nil
}

func filterTasksForGrading(tasks []*Task) []*Task {
	var filtered []*Task
	for _, t := range tasks {
		if t.Status == "filed" || t.Status == "implemented" {
			filtered = append(filtered, t)
		}
	}
	return filtered
}
