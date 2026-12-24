package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/daedalus-garage/labyrinth/internal/git"
	"github.com/daedalus-garage/labyrinth/internal/grade"
	"github.com/daedalus-garage/labyrinth/internal/render"
	"github.com/daedalus-garage/labyrinth/internal/store"
)

func resolveProject(st *store.Store, project string) (string, error) {
	if project != "" {
		_, err := st.GetProject(project)
		return project, err
	}
	repoPath, err := git.RepoRoot()
	if err != nil {
		return "", fmt.Errorf("no project: run labyrinth init inside a repo, or pass -p <project>")
	}
	name := filepath.Base(repoPath)
	_, err = st.GetProject(name)
	if err != nil {
		return "", fmt.Errorf("unknown project: %s — run labyrinth init in the repo, or pass -p <project>", name)
	}
	return name, nil
}

func cmdInit(ctx context.Context, st *store.Store, stdout, stderr io.Writer) int {
	repoPath, err := git.RepoRoot()
	if err != nil {
		fmt.Fprintln(stderr, "labyrinth: not a git repository")
		return 1
	}
	name := filepath.Base(repoPath)
	if err := st.RegisterProject(name, repoPath); err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "registered project %s at %s\n", name, repoPath)
	return 0
}

func cmdNew(ctx context.Context, st *store.Store, title, brief, desc, effort, priority, project string, stdout, stderr io.Writer) int {
	if project == "" {
		repoPath, err := git.RepoRoot()
		if err != nil {
			fmt.Fprintln(stderr, "labyrinth: no project: run labyrinth init inside a repo, or pass -p <project>")
			return 1
		}
		project = filepath.Base(repoPath)
		if _, err := st.GetProject(project); err != nil {
			if err := st.RegisterProject(project, repoPath); err != nil {
				fmt.Fprintf(stderr, "labyrinth: %v\n", err)
				return 1
			}
		}
	} else {
		if _, err := st.GetProject(project); err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
	}
	task, err := st.CreateTask(project, title, brief, desc, effort, priority)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "%d %s\n", task.ID, task.Slug)
	return 0
}

var validStates = map[string]bool{
	"filed": true, "started": true, "implemented": true, "merged": true,
	"indexed": true, "deleted": true, "deferred": true, "failed": true,
	"undefined": true,
}

func invalidStateMsg(status string) string {
	return fmt.Sprintf("labyrinth: invalid state: %s (must be one of: filed, started, implemented, merged, indexed, deleted, deferred, failed, undefined)\n", status)
}

func cmdList(ctx context.Context, st *store.Store, project, state, sortCol string, desc, jsonOut, branches, all bool, hide []string, stdout, stderr io.Writer) int {
	// The hidden set starts at {indexed, deleted} (closed bookkeeping); every
	// -h/--hide occurrence — repeatable, comma-separated values accepted —
	// is unioned in. An explicit -s state filter or -a reveals everything.
	hidden := map[string]bool{"indexed": true, "deleted": true}
	for _, occurrence := range hide {
		for _, s := range strings.Split(occurrence, ",") {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			if !validStates[s] {
				fmt.Fprint(stderr, invalidStateMsg(s))
				return 1
			}
			hidden[s] = true
		}
	}
	project, err := resolveProject(st, project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	tasks, err := st.ListTasks(project, state, sortCol, desc)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	if state == "" && !all {
		visible := tasks[:0]
		for _, t := range tasks {
			if !hidden[t.Status] {
				visible = append(visible, t)
			}
		}
		tasks = visible
	}
	if jsonOut {
		data, err := render.ToJSONList(tasks, branches)
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, string(data))
	} else {
		isTTY := render.IsTerminal(stdout)
		render.RenderListTable(tasks, stdout, isTTY, branches)
	}
	return 0
}

func cmdProjects(ctx context.Context, st *store.Store, jsonOut bool, stdout, stderr io.Writer) int {
	projects, err := st.ListProjects()
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	counts := make(map[string][2]int)
	for _, p := range projects {
		o, c, err := st.GetProjectTaskCounts(p.Name)
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		counts[p.Name] = [2]int{o, c}
	}
	if jsonOut {
		data, err := render.ToJSONProjects(projects, counts)
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, string(data))
	} else {
		isTTY := render.IsTerminal(stdout)
		render.RenderProjectsTable(projects, counts, stdout, isTTY)
	}
	return 0
}

func cmdShow(ctx context.Context, st *store.Store, ref, project string, jsonOut bool, stdout, stderr io.Writer) int {
	project, err := resolveProject(st, project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	task, err := st.ResolveTaskRef(project, ref)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	if jsonOut {
		data, err := render.ToJSONShow(task)
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, string(data))
	} else {
		render.RenderShow(task, stdout)
	}
	return 0
}

func cmdSet(ctx context.Context, st *store.Store, ref, title, brief, effort, priority, project string, stderr io.Writer) int {
	project, err := resolveProject(st, project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	task, err := st.ResolveTaskRef(project, ref)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	var t, b, e, pr *string
	if title != "" {
		t = &title
	}
	if brief != "" {
		b = &brief
	}
	if effort != "" {
		if effort == "-" {
			empty := ""
			e = &empty
		} else {
			e = &effort
		}
	}
	if priority != "" {
		if priority == "-" {
			empty := ""
			pr = &empty
		} else {
			pr = &priority
		}
	}
	if err := st.UpdateTaskFields(task.ID, t, b, e, pr); err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	return 0
}

func cmdEdit(ctx context.Context, st *store.Store, ref, project string, stderr io.Writer) int {
	project, err := resolveProject(st, project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	task, err := st.ResolveTaskRef(project, ref)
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
	if err := st.UpdateTaskFullDesc(task.ID, string(content)); err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	return 0
}

func cmdState(ctx context.Context, st *store.Store, ref, status, project string, stderr io.Writer) int {
	if !validStates[status] {
		fmt.Fprint(stderr, invalidStateMsg(status))
		return 1
	}
	project, err := resolveProject(st, project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	task, err := st.ResolveTaskRef(project, ref)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	if err := st.UpdateTaskStatus(task.ID, status); err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	return 0
}

func cmdAttach(ctx context.Context, st *store.Store, ref, branch, commitHash, project string, stderr io.Writer) int {
	project, err := resolveProject(st, project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	task, err := st.ResolveTaskRef(project, ref)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	repoPath, err := st.GetProjectRepoPath(project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	exists, err := git.BranchExists(ctx, repoPath, branch)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	if !exists {
		fmt.Fprintf(stderr, "labyrinth: branch not found: %s\n", branch)
		return 1
	}
	if err := st.UpdateTaskBranch(task.ID, branch); err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	if commitHash != "" {
		// Omitted --commit leaves any stored hash unchanged; a given hash is
		// stored verbatim (trimmed) with no repo validation.
		if err := st.UpdateTaskCommit(task.ID, strings.TrimSpace(commitHash)); err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
	}
	return 0
}

func cmdPrune(ctx context.Context, st *store.Store, args []string, project string, stderr io.Writer) int {
	project, err := resolveProject(st, project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	var ids []int64
	for _, ref := range args {
		task, err := st.ResolveTaskRef(project, ref)
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		ids = append(ids, task.ID)
	}
	count, err := st.PruneTasks(ids)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	if count > 0 {
		fmt.Fprintf(stderr, "pruned %d task(s)\n", count)
	}
	return 0
}

func cmdBranches(ctx context.Context, st *store.Store, project string, stdout, stderr io.Writer) int {
	project, err := resolveProject(st, project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	repoPath, err := st.GetProjectRepoPath(project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	branches, err := git.ForEachRef(ctx, repoPath)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	tasks, err := st.ListTasks(project, "", "", false)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	taskMap := make(map[string]*store.Task)
	for _, t := range tasks {
		if t.Branch != "" {
			taskMap[t.Branch] = t
		}
	}
	isTTY := render.IsTerminal(stdout)
	render.RenderBranches(branches, taskMap, stdout, isTTY)
	return 0
}

func cmdGrade(ctx context.Context, st *store.Store, taskRefs []string, project string, useDefault bool, branchRef, baseline, integration string, jsonOut bool, stdout, stderr io.Writer) int {
	project, err := resolveProject(st, project)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	results, err := grade.GradeTasks(ctx, st, project, taskRefs, branchRef, integration, baseline, useDefault)
	if err != nil {
		fmt.Fprintf(stderr, "labyrinth: %v\n", err)
		return 1
	}
	hasFailure := false
	for _, r := range results {
		if !r.Merged && (r.Branch != "" || r.CommitHash != "") {
			hasFailure = true
		}
	}
	if jsonOut {
		data, err := render.ToJSONGrade(results)
		if err != nil {
			fmt.Fprintf(stderr, "labyrinth: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, string(data))
	} else {
		isTTY := render.IsTerminal(stdout)
		render.RenderGrade(results, stdout, isTTY)
	}
	if hasFailure {
		return 1
	}
	return 0
}
