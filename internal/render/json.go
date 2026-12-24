package render

import (
	"encoding/json"

	"github.com/daedalus-garage/labyrinth/internal/grade"
	"github.com/daedalus-garage/labyrinth/internal/store"
)

type JSONTask struct {
	ID              int64   `json:"id"`
	UUID            string  `json:"uuid"`
	Project         string  `json:"project"`
	Slug            string  `json:"slug"`
	Title           string  `json:"title"`
	Brief           string  `json:"brief"`
	FullDesc        string  `json:"full_desc"`
	Status          string  `json:"status"`
	Branch          string  `json:"branch"`
	CommitHash      *string `json:"commit_hash,omitempty"`
	DateFiled       int64   `json:"date_filed"`
	ChangedStatusAt int64   `json:"changed_status_at"`
	Effort          string  `json:"effort"`
	Priority        string  `json:"priority"`
}

func ToJSONList(tasks []*store.Task, showCommit bool) ([]byte, error) {
	jtasks := make([]JSONTask, 0, len(tasks))
	for _, t := range tasks {
		jt := JSONTask{
			ID:              t.ID,
			UUID:            t.UUID,
			Project:         t.Project,
			Slug:            t.Slug,
			Title:           t.Title,
			Brief:           t.Brief,
			FullDesc:        t.FullDesc,
			Status:          t.Status,
			Branch:          t.Branch,
			DateFiled:       t.DateFiled,
			ChangedStatusAt: t.ChangedStatusAt,
			Effort:          t.EffectiveEffort(),
			Priority:        t.EffectivePriority(),
		}
		if showCommit {
			jt.CommitHash = &t.CommitHash
		}
		jtasks = append(jtasks, jt)
	}
	return json.MarshalIndent(jtasks, "", "  ")
}

func ToJSONProjects(projects []store.Project, counts map[string][2]int) ([]byte, error) {
	type JSONProject struct {
		Name     string `json:"name"`
		RepoPath string `json:"repo_path"`
		Open     int    `json:"open"`
		Closed   int    `json:"closed"`
	}
	jprojects := make([]JSONProject, 0, len(projects))
	for _, p := range projects {
		c := counts[p.Name]
		jprojects = append(jprojects, JSONProject{
			Name:     p.Name,
			RepoPath: p.RepoPath,
			Open:     c[0],
			Closed:   c[1],
		})
	}
	return json.MarshalIndent(jprojects, "", "  ")
}

func ToJSONShow(task *store.Task) ([]byte, error) {
	return json.MarshalIndent(JSONTask{
		ID:              task.ID,
		UUID:            task.UUID,
		Project:         task.Project,
		Slug:            task.Slug,
		Title:           task.Title,
		Brief:           task.Brief,
		FullDesc:        task.FullDesc,
		Status:          task.Status,
		Branch:          task.Branch,
		CommitHash:      &task.CommitHash,
		DateFiled:       task.DateFiled,
		ChangedStatusAt: task.ChangedStatusAt,
		Effort:          task.EffectiveEffort(),
		Priority:        task.EffectivePriority(),
	}, "", "  ")
}

func ToJSONGrade(results []grade.GradeResult) ([]byte, error) {
	type JSONGrade struct {
		TaskID   int64  `json:"task_id"`
		TaskSlug string `json:"task_slug"`
		Branch   string `json:"branch"`
		Merged   bool   `json:"merged"`
		Message  string `json:"message"`
		TipSHA   string `json:"tip_sha"`
		BaseSHA  string `json:"base_sha"`
	}
	jgrades := make([]JSONGrade, 0, len(results))
	for _, r := range results {
		jgrades = append(jgrades, JSONGrade{
			TaskID:   r.TaskID,
			TaskSlug: r.TaskSlug,
			Branch:   r.Branch,
			Merged:   r.Merged,
			Message:  r.Message,
			TipSHA:   r.TipSHA,
			BaseSHA:  r.BaseSHA,
		})
	}
	return json.MarshalIndent(jgrades, "", "  ")
}
