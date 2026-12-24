package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

type Project struct {
	Name     string
	RepoPath string
}

type Task struct {
	ID              int64
	UUID            string
	Project         string
	Slug            string
	Title           string
	Brief           string
	FullDesc        string
	Status          string
	Branch          string
	CommitHash      string
	DateFiled       int64
	ChangedStatusAt int64
	Effort          string
	Priority        string
}

// EffortDefault is what an unset effort (stored empty) reads as.
const EffortDefault = "low"

// EffortLevels are the built-in effort levels; custom values are stored verbatim.
var EffortLevels = []string{"low", "medium", "high"}

// PriorityDefault is what an unset priority (stored empty) reads as.
const PriorityDefault = "low"

// PriorityLevels are the built-in priority levels; custom values are stored verbatim.
var PriorityLevels = []string{"low", "medium", "high"}

// EffectiveEffort resolves the stored effort: empty means unset and reads as
// low, so every read surface reports an effective value without fallback logic.
func (t *Task) EffectiveEffort() string {
	if t.Effort == "" {
		return EffortDefault
	}
	return t.Effort
}

// EffectivePriority resolves the stored priority the same way as
// EffectiveEffort: empty means unset and reads as low.
func (t *Task) EffectivePriority() string {
	if t.Priority == "" {
		return PriorityDefault
	}
	return t.Priority
}

func OpenStore(dbPath string) (*Store, int64, error) {
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, 0, err
	}
	db, err := sql.Open("sqlite", dbPath+"?_journal_mode=WAL&_busy_timeout=5000")
	if err != nil {
		return nil, 0, err
	}
	s := &Store{db: db}
	if err := s.initSchema(); err != nil {
		return nil, 0, err
	}
	pruned, err := s.retentionSweep()
	if err != nil {
		return nil, 0, err
	}
	return s, pruned, nil
}

func OpenStoreReadOnly(dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+dbPath+"?_journal_mode=WAL&_busy_timeout=5000&mode=ro")
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	return s, nil
}

func (s *Store) initSchema() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS projects (
			name      TEXT PRIMARY KEY,
			repo_path TEXT NOT NULL DEFAULT ''
		);
		CREATE TABLE IF NOT EXISTS tasks (
			id                INTEGER PRIMARY KEY,
			uuid              TEXT NOT NULL,
			project           TEXT NOT NULL REFERENCES projects(name),
			slug              TEXT NOT NULL,
			title             TEXT NOT NULL,
			brief             TEXT NOT NULL DEFAULT '',
			full_desc         TEXT NOT NULL DEFAULT '',
			status            TEXT NOT NULL DEFAULT 'filed',
			branch            TEXT,
			commit_hash       TEXT,
			date_filed        INTEGER NOT NULL,
			changed_status_at INTEGER NOT NULL,
			effort            TEXT NOT NULL DEFAULT '',
			priority          TEXT NOT NULL DEFAULT ''
		);
		CREATE UNIQUE INDEX IF NOT EXISTS idx_tasks_project_slug ON tasks(project, slug);
	`)
	if err != nil {
		return err
	}
	return s.migrateSchema()
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) RegisterProject(name, repoPath string) error {
	_, err := s.db.Exec(
		`INSERT OR REPLACE INTO projects (name, repo_path) VALUES (?, ?)`,
		name, repoPath,
	)
	return err
}

func (s *Store) GetProject(name string) (*Project, error) {
	row := s.db.QueryRow(`SELECT name, repo_path FROM projects WHERE name = ?`, name)
	var p Project
	if err := row.Scan(&p.Name, &p.RepoPath); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("unknown project: %s — run labyrinth init in the repo, or pass -p <project>", name)
		}
		return nil, err
	}
	return &p, nil
}

func (s *Store) ListProjects() ([]Project, error) {
	rows, err := s.db.Query(`SELECT name, repo_path FROM projects ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var projects []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.Name, &p.RepoPath); err != nil {
			return nil, err
		}
		projects = append(projects, p)
	}
	return projects, nil
}

func slugify(title string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range title {
		if r >= 'a' && r <= 'z' {
			b.WriteRune(r)
			prevDash = false
		} else if r >= 'A' && r <= 'Z' {
			b.WriteRune(r - 'A' + 'a')
			prevDash = false
		} else if r >= '0' && r <= '9' {
			b.WriteRune(r)
			prevDash = false
		} else if r == ' ' || r == '-' || r == '_' {
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	s := b.String()
	s = strings.Trim(s, "-")
	if len(s) > 64 {
		s = s[:64]
		s = strings.TrimRight(s, "-")
	}
	return s
}

func (s *Store) CreateTask(project, title, brief, fullDesc, effort, priority string) (*Task, error) {
	slug := slugify(title)
	now := time.Now().Unix()
	uuid := generateUUID()
	if slug == "" {
		slug = uuid
	}
	var existing string
	err := s.db.QueryRow(
		`SELECT slug FROM tasks WHERE project = ? AND slug = ?`,
		project, slug,
	).Scan(&existing)
	if err == nil {
		return nil, fmt.Errorf("duplicate slug: %s", slug)
	}
	if err != sql.ErrNoRows {
		return nil, err
	}
	res, err := s.db.Exec(
		`INSERT INTO tasks (uuid, project, slug, title, brief, full_desc, status, date_filed, changed_status_at, effort, priority)
		 VALUES (?, ?, ?, ?, ?, ?, 'filed', ?, ?, ?, ?)`,
		uuid, project, slug, title, brief, fullDesc, now, now, effort, priority,
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetTaskByID(id)
}

func (s *Store) GetTaskByID(id int64) (*Task, error) {
	row := s.db.QueryRow(
		`SELECT id, uuid, project, slug, title, brief, full_desc, status, COALESCE(branch, ''), COALESCE(commit_hash, ''), date_filed, changed_status_at, effort, priority
		 FROM tasks WHERE id = ?`, id,
	)
	var t Task
	if err := row.Scan(&t.ID, &t.UUID, &t.Project, &t.Slug, &t.Title, &t.Brief, &t.FullDesc, &t.Status, &t.Branch, &t.CommitHash, &t.DateFiled, &t.ChangedStatusAt, &t.Effort, &t.Priority); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("task not found")
		}
		return nil, err
	}
	return &t, nil
}

func (s *Store) ResolveTaskRef(project, ref string) (*Task, error) {
	if ref == "" {
		return nil, fmt.Errorf("task not found")
	}
	notInProject := false
	if id, err := parseInt(ref); err == nil {
		t, err := s.GetTaskByID(id)
		if err == nil {
			if t.Project != project {
				notInProject = true
			} else {
				return t, nil
			}
		}
	}
	var tasks []*Task
	rows, err := s.db.Query(
		`SELECT id, uuid, project, slug, title, brief, full_desc, status, COALESCE(branch, ''), COALESCE(commit_hash, ''), date_filed, changed_status_at, effort, priority
		 FROM tasks WHERE project = ? AND slug = ?`,
		project, ref,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var t Task
		if err := rows.Scan(&t.ID, &t.UUID, &t.Project, &t.Slug, &t.Title, &t.Brief, &t.FullDesc, &t.Status, &t.Branch, &t.CommitHash, &t.DateFiled, &t.ChangedStatusAt, &t.Effort, &t.Priority); err != nil {
			return nil, err
		}
		tasks = append(tasks, &t)
	}
	if len(tasks) == 1 {
		return tasks[0], nil
	}
	if len(tasks) > 1 {
		var slugs []string
		for _, t := range tasks {
			slugs = append(slugs, t.Slug)
		}
		return nil, fmt.Errorf("ambiguous task reference: %s (candidates: %s)", ref, strings.Join(slugs, ", "))
	}
	likeRef := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(ref) + "%"
	rows, err = s.db.Query(
		`SELECT id, uuid, project, slug, title, brief, full_desc, status, COALESCE(branch, ''), COALESCE(commit_hash, ''), date_filed, changed_status_at, effort, priority
		 FROM tasks WHERE project = ? AND slug LIKE ? ESCAPE '\' ORDER BY slug`,
		project, likeRef,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var t Task
		if err := rows.Scan(&t.ID, &t.UUID, &t.Project, &t.Slug, &t.Title, &t.Brief, &t.FullDesc, &t.Status, &t.Branch, &t.CommitHash, &t.DateFiled, &t.ChangedStatusAt, &t.Effort, &t.Priority); err != nil {
			return nil, err
		}
		tasks = append(tasks, &t)
	}
	if len(tasks) == 0 {
		if notInProject {
			return nil, fmt.Errorf("task not found in project %s", project)
		}
		return nil, fmt.Errorf("task not found")
	}
	if len(tasks) > 1 {
		var slugs []string
		for _, t := range tasks {
			slugs = append(slugs, t.Slug)
		}
		return nil, fmt.Errorf("ambiguous task reference: %s (candidates: %s)", ref, strings.Join(slugs, ", "))
	}
	return tasks[0], nil
}

func parseInt(s string) (int64, error) {
	if s == "" {
		return 0, fmt.Errorf("not an integer")
	}
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("not an integer")
		}
		d := int64(c - '0')
		if n > (math.MaxInt64-d)/10 {
			return 0, fmt.Errorf("integer out of range")
		}
		n = n*10 + d
	}
	return n, nil
}

func generateUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
			time.Now().UnixNano()&0xffffffff,
			time.Now().UnixNano()>>32&0xffff,
			0x4000|(time.Now().UnixNano()>>48&0x0fff),
			0x8000|(time.Now().UnixNano()>>16&0x3fff),
			time.Now().UnixNano()&0xffffffffffff,
		)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hex.EncodeToString(b[0:4]),
		hex.EncodeToString(b[4:6]),
		hex.EncodeToString(b[6:8]),
		hex.EncodeToString(b[8:10]),
		hex.EncodeToString(b[10:16]),
	)
}

// sortColumns maps the --sort column names to their SQL expressions; the
// whitelist doubles as the injection guard for the interpolated ORDER BY.
var sortColumns = map[string]string{
	"id":       "id",
	"status":   "status",
	"effort":   "effort",
	"priority": "priority",
	"slug":     "slug",
	"changed":  "changed_status_at",
}

func (s *Store) ListTasks(project, stateFilter, sortCol string, desc bool) ([]*Task, error) {
	query := `SELECT id, uuid, project, slug, title, brief, full_desc, status, COALESCE(branch, ''), COALESCE(commit_hash, ''), date_filed, changed_status_at, effort, priority FROM tasks WHERE project = ?`
	args := []any{project}
	if stateFilter != "" {
		query += ` AND status = ?`
		args = append(args, stateFilter)
	}
	if sortCol != "" {
		col, ok := sortColumns[sortCol]
		if !ok {
			return nil, fmt.Errorf("unknown sort column: %s (must be one of: id, status, effort, priority, slug, changed)", sortCol)
		}
		// effort/priority sort as stored text (alphabetical), a stamped
		// limitation; ordinal ordering would need a level→rank mapping here.
		order := col
		if desc {
			order += " DESC"
		}
		query += ` ORDER BY ` + order + `, id ASC`
	} else {
		query += ` ORDER BY CASE status WHEN 'implemented' THEN 1 WHEN 'merged' THEN 2 WHEN 'filed' THEN 3 ELSE 0 END ASC, changed_status_at ASC, id ASC`
	}
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tasks []*Task
	for rows.Next() {
		var t Task
		if err := rows.Scan(&t.ID, &t.UUID, &t.Project, &t.Slug, &t.Title, &t.Brief, &t.FullDesc, &t.Status, &t.Branch, &t.CommitHash, &t.DateFiled, &t.ChangedStatusAt, &t.Effort, &t.Priority); err != nil {
			return nil, err
		}
		tasks = append(tasks, &t)
	}
	return tasks, nil
}

func (s *Store) UpdateTaskFields(id int64, title, brief, effort, priority *string) error {
	t, err := s.GetTaskByID(id)
	if err != nil {
		return err
	}
	if title != nil {
		newSlug := slugify(*title)
		if newSlug == "" {
			newSlug = t.UUID
		}
		if newSlug != t.Slug {
			var existing string
			err := s.db.QueryRow(
				`SELECT slug FROM tasks WHERE project = ? AND slug = ? AND id != ?`,
				t.Project, newSlug, id,
			).Scan(&existing)
			if err == nil {
				return fmt.Errorf("duplicate slug: %s", newSlug)
			}
			if err != sql.ErrNoRows {
				return err
			}
		}
		t.Slug = newSlug
		t.Title = *title
	}
	if brief != nil {
		t.Brief = *brief
	}
	if effort != nil {
		t.Effort = *effort
	}
	if priority != nil {
		t.Priority = *priority
	}
	_, err = s.db.Exec(
		`UPDATE tasks SET slug = ?, title = ?, brief = ?, effort = ?, priority = ? WHERE id = ?`,
		t.Slug, t.Title, t.Brief, t.Effort, t.Priority, id,
	)
	return err
}

func (s *Store) UpdateTaskFullDesc(id int64, fullDesc string) error {
	_, err := s.db.Exec(`UPDATE tasks SET full_desc = ? WHERE id = ?`, fullDesc, id)
	return err
}

func (s *Store) UpdateTaskStatus(id int64, status string) error {
	now := time.Now().Unix()
	_, err := s.db.Exec(
		`UPDATE tasks SET status = ?, changed_status_at = ? WHERE id = ?`,
		status, now, id,
	)
	return err
}

func (s *Store) UpdateTaskBranch(id int64, branch string) error {
	_, err := s.db.Exec(`UPDATE tasks SET branch = ? WHERE id = ?`, branch, id)
	return err
}

func (s *Store) UpdateTaskCommit(id int64, commitHash string) error {
	_, err := s.db.Exec(`UPDATE tasks SET commit_hash = ? WHERE id = ?`, commitHash, id)
	return err
}

func (s *Store) retentionSweep() (int64, error) {
	cutoff := time.Now().Unix() - 14*24*60*60
	res, err := s.db.Exec(
		`UPDATE tasks SET full_desc = '' WHERE status IN ('merged', 'indexed', 'deleted') AND changed_status_at < ? AND full_desc != ''`,
		cutoff,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) PruneTasks(ids []int64) (int64, error) {
	if len(ids) == 0 {
		return s.retentionSweep()
	}
	placeholders := strings.Repeat("?,", len(ids))
	placeholders = placeholders[:len(placeholders)-1]
	query := fmt.Sprintf(`UPDATE tasks SET full_desc = '' WHERE id IN (%s) AND full_desc != ''`, placeholders)
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	res, err := s.db.Exec(query, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) GetDistinctEfforts(project string) ([]string, error) {
	rows, err := s.db.Query(
		`SELECT DISTINCT effort FROM tasks WHERE project = ? AND effort != '' ORDER BY effort`,
		project,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var efforts []string
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			return nil, err
		}
		efforts = append(efforts, e)
	}
	return efforts, nil
}

func (s *Store) GetDistinctPriorities(project string) ([]string, error) {
	rows, err := s.db.Query(
		`SELECT DISTINCT priority FROM tasks WHERE project = ? AND priority != '' ORDER BY priority`,
		project,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var priorities []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		priorities = append(priorities, p)
	}
	return priorities, nil
}

func (s *Store) GetProjectTaskCounts(project string) (open, closed int, err error) {
	row := s.db.QueryRow(
		`SELECT 
			SUM(CASE WHEN status IN ('filed', 'started', 'implemented', 'deferred', 'failed', 'undefined') THEN 1 ELSE 0 END),
			SUM(CASE WHEN status IN ('merged', 'indexed', 'deleted') THEN 1 ELSE 0 END)
		 FROM tasks WHERE project = ?`, project,
	)
	var o, c sql.NullInt64
	if err := row.Scan(&o, &c); err != nil {
		return 0, 0, err
	}
	return int(o.Int64), int(c.Int64), nil
}

func (s *Store) GetProjectRepoPath(name string) (string, error) {
	p, err := s.GetProject(name)
	if err != nil {
		return "", err
	}
	if p.RepoPath == "" {
		return "", fmt.Errorf("no repo registered for project: %s", name)
	}
	return p.RepoPath, nil
}
