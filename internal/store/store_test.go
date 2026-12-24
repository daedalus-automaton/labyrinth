package store

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	store, _, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	return store, dbPath
}

func TestOpenStoreCreatesSchema(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	var count int
	err := store.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('projects', 'tasks')`).Scan(&count)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if count != 2 {
		t.Errorf("expected 2 tables, got %d", count)
	}
}

func TestRegisterProject(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	err := store.RegisterProject("testproj", "/path/to/repo")
	if err != nil {
		t.Fatalf("RegisterProject: %v", err)
	}

	p, err := store.GetProject("testproj")
	if err != nil {
		t.Fatalf("GetProject: %v", err)
	}
	if p.Name != "testproj" || p.RepoPath != "/path/to/repo" {
		t.Errorf("got %+v, want name=testproj repo_path=/path/to/repo", p)
	}
}

func TestRegisterProjectIdempotent(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	err := store.RegisterProject("testproj", "/path/to/repo")
	if err != nil {
		t.Fatalf("first RegisterProject: %v", err)
	}
	err = store.RegisterProject("testproj", "/path/to/repo")
	if err != nil {
		t.Fatalf("second RegisterProject: %v", err)
	}

	p, err := store.GetProject("testproj")
	if err != nil {
		t.Fatalf("GetProject: %v", err)
	}
	if p.Name != "testproj" {
		t.Errorf("got %+v", p)
	}
}

func TestGetProjectUnknown(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	_, err := store.GetProject("unknown")
	if err == nil {
		t.Fatal("expected error for unknown project")
	}
	if !strings.Contains(err.Error(), "unknown project: unknown") {
		t.Errorf("wrong error: %v", err)
	}
}

func TestListProjects(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("proj-a", "/path/a")
	store.RegisterProject("proj-b", "/path/b")

	projects, err := store.ListProjects()
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(projects) != 2 {
		t.Fatalf("expected 2 projects, got %d", len(projects))
	}
	if projects[0].Name != "proj-a" || projects[1].Name != "proj-b" {
		t.Errorf("unexpected order: %+v", projects)
	}
}

func TestCreateTask(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")

	task, err := store.CreateTask("testproj", "Test Task", "Brief description", "Full description", "high", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	if task.Title != "Test Task" {
		t.Errorf("title: got %q, want %q", task.Title, "Test Task")
	}
	if task.Brief != "Brief description" {
		t.Errorf("brief: got %q, want %q", task.Brief, "Brief description")
	}
	if task.FullDesc != "Full description" {
		t.Errorf("full_desc: got %q, want %q", task.FullDesc, "Full description")
	}
	if task.Status != "filed" {
		t.Errorf("status: got %q, want %q", task.Status, "filed")
	}
	if task.Effort != "high" {
		t.Errorf("effort: got %q, want %q", task.Effort, "high")
	}
	if task.UUID == "" {
		t.Error("uuid should be generated")
	}
	if task.Slug == "" {
		t.Error("slug should be derived")
	}
	if task.DateFiled == 0 {
		t.Error("date_filed should be set")
	}
	if task.ChangedStatusAt == 0 {
		t.Error("changed_status_at should be set")
	}
}

func TestCreateTaskGeneratesUUID(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")

	task, err := store.CreateTask("testproj", "Test Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	if task.UUID == "" {
		t.Fatal("uuid should not be empty")
	}
	parts := strings.Split(task.UUID, "-")
	if len(parts) != 5 {
		t.Errorf("uuid format wrong: %q", task.UUID)
	}
	if len(task.UUID) != 36 {
		t.Errorf("uuid length wrong: %d", len(task.UUID))
	}
}

func TestCreateTaskSlugDerivation(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")

	task, err := store.CreateTask("testproj", "My Test Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	if task.Slug != "my-test-task" {
		t.Errorf("slug: got %q, want %q", task.Slug, "my-test-task")
	}
}

func TestCreateTaskSlugFallbackToUUID(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")

	task, err := store.CreateTask("testproj", "🎉🎊", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	if task.Slug != task.UUID {
		t.Errorf("slug should fall back to uuid: got %q, want %q", task.Slug, task.UUID)
	}
}

func TestCreateTaskSlugLengthCap(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")

	longTitle := strings.Repeat("a-", 40)
	task, err := store.CreateTask("testproj", longTitle, "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	if len(task.Slug) > 64 {
		t.Errorf("slug too long: %d chars: %q", len(task.Slug), task.Slug)
	}
}

func TestCreateTaskDuplicateSlugError(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")

	_, err := store.CreateTask("testproj", "Test Task", "Brief 1", "Desc 1", "", "")
	if err != nil {
		t.Fatalf("first CreateTask: %v", err)
	}

	_, err = store.CreateTask("testproj", "Test Task", "Brief 2", "Desc 2", "", "")
	if err == nil {
		t.Fatal("expected duplicate slug error")
	}
	if !strings.Contains(err.Error(), "duplicate slug") {
		t.Errorf("wrong error: %v", err)
	}
}

func TestCreateTaskSameSlugDifferentProjects(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("proj-a", "/path/a")
	store.RegisterProject("proj-b", "/path/b")

	_, err := store.CreateTask("proj-a", "Test Task", "Brief 1", "Desc 1", "", "")
	if err != nil {
		t.Fatalf("CreateTask proj-a: %v", err)
	}

	_, err = store.CreateTask("proj-b", "Test Task", "Brief 2", "Desc 2", "", "")
	if err != nil {
		t.Fatalf("CreateTask proj-b: %v", err)
	}
}

func TestGetTaskByID(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, err := store.CreateTask("testproj", "Test Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	task, err := store.GetTaskByID(created.ID)
	if err != nil {
		t.Fatalf("GetTaskByID: %v", err)
	}
	if task.ID != created.ID {
		t.Errorf("ID mismatch: got %d, want %d", task.ID, created.ID)
	}
	if task.UUID != created.UUID {
		t.Errorf("UUID mismatch: got %q, want %q", task.UUID, created.UUID)
	}
}

func TestGetTaskByIDNotFound(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	_, err := store.GetTaskByID(999)
	if err == nil {
		t.Fatal("expected error for not found")
	}
	if !strings.Contains(err.Error(), "task not found") {
		t.Errorf("wrong error: %v", err)
	}
}

func TestResolveTaskRefByID(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, err := store.CreateTask("testproj", "Test Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	task, err := store.ResolveTaskRef("testproj", "1")
	if err != nil {
		t.Fatalf("ResolveTaskRef: %v", err)
	}
	if task.ID != created.ID {
		t.Errorf("ID mismatch: got %d, want %d", task.ID, created.ID)
	}
}

func TestResolveTaskRefBySlug(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, err := store.CreateTask("testproj", "Test Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	task, err := store.ResolveTaskRef("testproj", created.Slug)
	if err != nil {
		t.Fatalf("ResolveTaskRef: %v", err)
	}
	if task.ID != created.ID {
		t.Errorf("ID mismatch: got %d, want %d", task.ID, created.ID)
	}
}

func TestResolveTaskRefNumericSlugFallthrough(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, err := store.CreateTask("testproj", "777", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	task, err := store.ResolveTaskRef("testproj", "777")
	if err != nil {
		t.Fatalf("ResolveTaskRef numeric ref should fall through to slug: %v", err)
	}
	if task.ID != created.ID {
		t.Errorf("ID mismatch: got %d, want %d", task.ID, created.ID)
	}
}

func TestResolveTaskRefByPrefix(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, err := store.CreateTask("testproj", "Unique Task Name", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	prefix := created.Slug[:4]
	task, err := store.ResolveTaskRef("testproj", prefix)
	if err != nil {
		t.Fatalf("ResolveTaskRef: %v", err)
	}
	if task.ID != created.ID {
		t.Errorf("ID mismatch: got %d, want %d", task.ID, created.ID)
	}
}

func TestResolveTaskRefAmbiguousPrefix(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	_, err := store.CreateTask("testproj", "Task Alpha", "Brief 1", "Desc 1", "", "")
	if err != nil {
		t.Fatalf("CreateTask 1: %v", err)
	}
	_, err = store.CreateTask("testproj", "Task Beta", "Brief 2", "Desc 2", "", "")
	if err != nil {
		t.Fatalf("CreateTask 2: %v", err)
	}

	_, err = store.ResolveTaskRef("testproj", "task")
	if err == nil {
		t.Fatal("expected ambiguous error")
	}
	if !strings.Contains(err.Error(), "ambiguous task reference") {
		t.Errorf("wrong error: %v", err)
	}
	if !strings.Contains(err.Error(), "task-alpha") || !strings.Contains(err.Error(), "task-beta") {
		t.Errorf("error should list candidates: %v", err)
	}
}

func TestResolveTaskRefNotFound(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")

	_, err := store.ResolveTaskRef("testproj", "nonexistent")
	if err == nil {
		t.Fatal("expected not found error")
	}
	if !strings.Contains(err.Error(), "task not found") {
		t.Errorf("wrong error: %v", err)
	}
}

func TestResolveTaskRefWrongProject(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("proj-a", "/path/a")
	store.RegisterProject("proj-b", "/path/b")
	created, err := store.CreateTask("proj-a", "Test Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	_, err = store.ResolveTaskRef("proj-b", strconv.FormatInt(created.ID, 10))
	if err == nil {
		t.Fatal("expected error for task in different project")
	}
	if !strings.Contains(err.Error(), "task not found in project") {
		t.Errorf("wrong error: %v", err)
	}
}

func TestResolveTaskRefEmpty(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	if _, err := store.CreateTask("testproj", "Task One", "Brief", "Desc", "", ""); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	_, err := store.ResolveTaskRef("testproj", "")
	if err == nil {
		t.Fatal("expected error for empty ref in one-task project")
	}
	if !strings.Contains(err.Error(), "task not found") {
		t.Errorf("wrong error: %v", err)
	}

	if _, err := store.CreateTask("testproj", "Task Two", "Brief", "Desc", "", ""); err != nil {
		t.Fatalf("CreateTask 2: %v", err)
	}

	_, err = store.ResolveTaskRef("testproj", "")
	if err == nil {
		t.Fatal("expected error for empty ref in two-task project")
	}
	if !strings.Contains(err.Error(), "task not found") {
		t.Errorf("wrong error: %v", err)
	}
}

func TestResolveTaskRefCrossProjectNumericSlug(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("proj-a", "/path/a")
	store.RegisterProject("proj-b", "/path/b")
	other, err := store.CreateTask("proj-b", "Other Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask proj-b: %v", err)
	}
	digit := strconv.FormatInt(other.ID, 10)
	created, err := store.CreateTask("proj-a", digit, "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask proj-a: %v", err)
	}

	task, err := store.ResolveTaskRef("proj-a", digit)
	if err != nil {
		t.Fatalf("ResolveTaskRef: %v", err)
	}
	if task.ID != created.ID {
		t.Errorf("ID mismatch: got %d, want %d", task.ID, created.ID)
	}
}

func TestResolveTaskRefLikeEscaping(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	if _, err := store.CreateTask("testproj", "ab-c", "Brief", "Desc", "", ""); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	for _, ref := range []string{"a_", "%"} {
		_, err := store.ResolveTaskRef("testproj", ref)
		if err == nil {
			t.Errorf("ref %q should not match any task", ref)
			continue
		}
		if !strings.Contains(err.Error(), "task not found") {
			t.Errorf("ref %q: wrong error: %v", ref, err)
		}
	}
}

func TestResolveTaskRefOverflowNumericSlug(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	if _, err := store.CreateTask("testproj", "Task One", "Brief", "Desc", "", ""); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	created, err := store.CreateTask("testproj", "18446744073709551617", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	task, err := store.ResolveTaskRef("testproj", "18446744073709551617")
	if err != nil {
		t.Fatalf("ResolveTaskRef: %v", err)
	}
	if task.ID != created.ID {
		t.Errorf("ID mismatch: got %d, want %d", task.ID, created.ID)
	}
}

func TestListTasks(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	store.CreateTask("testproj", "Task A", "Brief A", "Desc A", "", "")
	store.CreateTask("testproj", "Task B", "Brief B", "Desc B", "", "")
	store.CreateTask("testproj", "Task C", "Brief C", "Desc C", "", "")

	tasks, err := store.ListTasks("testproj", "", "", false)
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	if len(tasks) != 3 {
		t.Fatalf("expected 3 tasks, got %d", len(tasks))
	}
}

func TestListTasksStateFilter(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	t1, _ := store.CreateTask("testproj", "Task 1", "B", "D", "", "")
	t2, _ := store.CreateTask("testproj", "Task 2", "B", "D", "", "")
	t3, _ := store.CreateTask("testproj", "Task 3", "B", "D", "", "")

	store.UpdateTaskStatus(t2.ID, "implemented")
	store.UpdateTaskStatus(t3.ID, "merged")

	tasks, err := store.ListTasks("testproj", "filed", "", false)
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	if len(tasks) != 1 || tasks[0].ID != t1.ID {
		t.Errorf("expected 1 filed task, got %d: %+v", len(tasks), tasks)
	}

	tasks, err = store.ListTasks("testproj", "implemented", "", false)
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	if len(tasks) != 1 || tasks[0].ID != t2.ID {
		t.Errorf("expected 1 implemented task, got %d", len(tasks))
	}
}

// priority sorts as stored text (a stamped limitation): unset stored as ""
// sorts first ascending, then "high" < "low" < "medium" alphabetically.
// --desc inverts the same order.
func TestListTasksSortPriority(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	unset, _ := store.CreateTask("testproj", "Unset Task", "B", "D", "", "")
	high, _ := store.CreateTask("testproj", "High Task", "B", "D", "", "high")
	low, _ := store.CreateTask("testproj", "Low Task", "B", "D", "", "low")
	medium, _ := store.CreateTask("testproj", "Medium Task", "B", "D", "", "medium")

	tasks, err := store.ListTasks("testproj", "", "priority", false)
	if err != nil {
		t.Fatalf("ListTasks sort priority: %v", err)
	}
	gotIDs := []int64{}
	for _, task := range tasks {
		gotIDs = append(gotIDs, task.ID)
	}
	wantAsc := []int64{unset.ID, high.ID, low.ID, medium.ID}
	if !slices.Equal(gotIDs, wantAsc) {
		t.Errorf("ascending text sort: got %v, want %v", gotIDs, wantAsc)
	}

	tasks, err = store.ListTasks("testproj", "", "priority", true)
	if err != nil {
		t.Fatalf("ListTasks sort priority desc: %v", err)
	}
	gotIDs = gotIDs[:0]
	for _, task := range tasks {
		gotIDs = append(gotIDs, task.ID)
	}
	wantDesc := []int64{medium.ID, low.ID, high.ID, unset.ID}
	if !slices.Equal(gotIDs, wantDesc) {
		t.Errorf("descending text sort: got %v, want %v", gotIDs, wantDesc)
	}
}

// Ties on the sort column break by id ascending in both directions, so the
// order stays deterministic.
func TestListTasksSortTieBreaksOnID(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	t1, _ := store.CreateTask("testproj", "Task One", "B", "D", "", "")
	t2, _ := store.CreateTask("testproj", "Task Two", "B", "D", "", "")
	t3, _ := store.CreateTask("testproj", "Task Three", "B", "D", "", "")

	tasks, err := store.ListTasks("testproj", "", "status", false)
	if err != nil {
		t.Fatalf("ListTasks sort status: %v", err)
	}
	gotIDs := []int64{}
	for _, task := range tasks {
		gotIDs = append(gotIDs, task.ID)
	}
	if !slices.Equal(gotIDs, []int64{t1.ID, t2.ID, t3.ID}) {
		t.Errorf("ascending ties should break by id asc: got %v", gotIDs)
	}

	tasks, err = store.ListTasks("testproj", "", "status", true)
	if err != nil {
		t.Fatalf("ListTasks sort status desc: %v", err)
	}
	gotIDs = gotIDs[:0]
	for _, task := range tasks {
		gotIDs = append(gotIDs, task.ID)
	}
	if !slices.Equal(gotIDs, []int64{t1.ID, t2.ID, t3.ID}) {
		t.Errorf("descending ties should break by id asc: got %v", gotIDs)
	}
}

// Every -S column sorts with distinct values here, ascending and descending.
// Titles, efforts, priorities, statuses and stamps are chosen so each column's
// expected order differs from creation order and from every other column's
// order, and no row ties on any sort column, so a wrong whitelist mapping or
// an inverted direction cannot pass by accident.
func TestListTasksSortEveryColumn(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	t1, _ := store.CreateTask("testproj", "Zulu Task", "B", "D", "high", "")
	t2, _ := store.CreateTask("testproj", "Alpha Task", "B", "D", "low", "medium")
	t3, _ := store.CreateTask("testproj", "Mike Task", "B", "D", "", "high")
	t4, _ := store.CreateTask("testproj", "Bravo Task", "B", "D", "medium", "low")

	store.UpdateTaskStatus(t1.ID, "filed")
	store.UpdateTaskStatus(t2.ID, "deferred")
	store.UpdateTaskStatus(t3.ID, "merged")
	store.UpdateTaskStatus(t4.ID, "deleted")

	// UpdateTaskStatus pinned every row to the same second; distinct stamps
	// give -S changed something to discriminate.
	now := time.Now().Unix()
	stamps := map[int64]int64{t1.ID: now - 3, t2.ID: now - 4, t3.ID: now - 2, t4.ID: now - 1}
	for id, at := range stamps {
		if _, err := store.db.Exec(`UPDATE tasks SET changed_status_at = ? WHERE id = ?`, at, id); err != nil {
			t.Fatalf("stamp task %d: %v", id, err)
		}
	}

	// Text columns sort as stored text: -S status pins the raw-text order
	// deferred < deleted < filed < merged; -S effort and -S priority sort
	// unset ("") < high < low < medium; -S changed maps to changed_status_at.
	tests := []struct {
		col      string
		wantAsc  []int64
		wantDesc []int64
	}{
		{"id", []int64{t1.ID, t2.ID, t3.ID, t4.ID}, []int64{t4.ID, t3.ID, t2.ID, t1.ID}},
		{"status", []int64{t2.ID, t4.ID, t1.ID, t3.ID}, []int64{t3.ID, t1.ID, t4.ID, t2.ID}},
		{"effort", []int64{t3.ID, t1.ID, t2.ID, t4.ID}, []int64{t4.ID, t2.ID, t1.ID, t3.ID}},
		{"priority", []int64{t1.ID, t3.ID, t4.ID, t2.ID}, []int64{t2.ID, t4.ID, t3.ID, t1.ID}},
		{"slug", []int64{t2.ID, t4.ID, t3.ID, t1.ID}, []int64{t1.ID, t3.ID, t4.ID, t2.ID}},
		{"changed", []int64{t2.ID, t1.ID, t3.ID, t4.ID}, []int64{t4.ID, t3.ID, t1.ID, t2.ID}},
	}
	for _, tt := range tests {
		t.Run(tt.col, func(t *testing.T) {
			for _, desc := range []bool{false, true} {
				tasks, err := store.ListTasks("testproj", "", tt.col, desc)
				if err != nil {
					t.Fatalf("ListTasks -S %s desc=%v: %v", tt.col, desc, err)
				}
				got := make([]int64, 0, len(tasks))
				for _, task := range tasks {
					got = append(got, task.ID)
				}
				want := tt.wantAsc
				if desc {
					want = tt.wantDesc
				}
				if !slices.Equal(got, want) {
					t.Errorf("-S %s desc=%v: got %v, want %v", tt.col, desc, got, want)
				}
			}
		})
	}
}

// An unknown --sort column is a usage error naming the valid columns.
func TestListTasksSortUnknownColumn(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	store.CreateTask("testproj", "Task One", "B", "D", "", "")

	_, err := store.ListTasks("testproj", "", "bogus", false)
	if err == nil {
		t.Fatal("expected error for unknown sort column")
	}
	if !strings.Contains(err.Error(), "unknown sort column: bogus") {
		t.Errorf("wrong error: %v", err)
	}
	for _, col := range []string{"id", "status", "effort", "priority", "slug", "changed"} {
		if !strings.Contains(err.Error(), col) {
			t.Errorf("error should name valid column %q: %v", col, err)
		}
	}
}

// ListTasks carries no effort filter (strict CRU): every task of the project
// comes back with its effort stored verbatim, unset staying the empty string.
func TestListTasksEffortVerbatim(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	builtin, _ := store.CreateTask("testproj", "Task A", "B", "D", "high", "")
	custom, _ := store.CreateTask("testproj", "Task B", "B", "D", "sprint-critical", "")
	unset, _ := store.CreateTask("testproj", "Task C", "B", "D", "", "")

	tasks, err := store.ListTasks("testproj", "", "", false)
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	if len(tasks) != 3 {
		t.Fatalf("expected 3 tasks, got %d", len(tasks))
	}

	byID := make(map[int64]*Task, len(tasks))
	for _, task := range tasks {
		byID[task.ID] = task
	}
	if got := byID[builtin.ID].Effort; got != "high" {
		t.Errorf("builtin effort not stored: got %q, want %q", got, "high")
	}
	if got := byID[custom.ID].Effort; got != "sprint-critical" {
		t.Errorf("custom effort not stored verbatim: got %q, want %q", got, "sprint-critical")
	}
	if got := byID[unset.ID].Effort; got != "" {
		t.Errorf("unset effort should store empty, got %q", got)
	}
	if got := byID[unset.ID].EffectiveEffort(); got != "low" {
		t.Errorf("unset effort should read low, got %q", got)
	}
}

// ListTasks ranks by status tier first — unlisted states above implemented,
// implemented above merged, merged above filed — and orders within each tier
// by changed_status_at ASC. The stamps here run opposite to the tier ranks,
// so a pure changed_status_at sort would produce the exact reverse order.
func TestListTasksSortOrder(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	s, _ := store.CreateTask("testproj", "Started", "B", "D", "", "")
	i1, _ := store.CreateTask("testproj", "Implemented 1", "B", "D", "", "")
	i2, _ := store.CreateTask("testproj", "Implemented 2", "B", "D", "", "")
	m, _ := store.CreateTask("testproj", "Merged", "B", "D", "", "")
	f, _ := store.CreateTask("testproj", "Filed", "B", "D", "", "")

	store.UpdateTaskStatus(s.ID, "started")
	store.UpdateTaskStatus(i1.ID, "implemented")
	store.UpdateTaskStatus(i2.ID, "implemented")
	store.UpdateTaskStatus(m.ID, "merged")
	store.UpdateTaskStatus(f.ID, "filed")

	// Lower tiers carry older stamps: ordering by time alone would list
	// filed first and started last.
	now := time.Now().Unix()
	stamps := map[int64]int64{s.ID: now, i2.ID: now - 1, i1.ID: now - 2, m.ID: now - 3, f.ID: now - 4}
	for id, at := range stamps {
		if _, err := store.db.Exec(`UPDATE tasks SET changed_status_at = ? WHERE id = ?`, at, id); err != nil {
			t.Fatalf("stamp task %d: %v", id, err)
		}
	}

	tasks, err := store.ListTasks("testproj", "", "", false)
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	if len(tasks) != 5 {
		t.Fatalf("expected 5 tasks, got %d", len(tasks))
	}
	want := []int64{s.ID, i1.ID, i2.ID, m.ID, f.ID}
	got := make([]int64, 0, len(tasks))
	for _, task := range tasks {
		got = append(got, task.ID)
	}
	if !slices.Equal(want, got) {
		t.Errorf("wrong tier order: got %v, want %v", got, want)
	}

	// --desc without a sort column is a no-op: the default tier order
	// applies unchanged.
	tasks, err = store.ListTasks("testproj", "", "", true)
	if err != nil {
		t.Fatalf("ListTasks desc without sort column: %v", err)
	}
	got = got[:0]
	for _, task := range tasks {
		got = append(got, task.ID)
	}
	if !slices.Equal(want, got) {
		t.Errorf("--desc without -S should keep the default order: got %v, want %v", got, want)
	}
}

// A merged task stamped days ago still lists above a freshly filed task:
// tier rank outranks changed_status_at across the merged/filed boundary,
// and a single-state filter keeps the same internal ordering.
func TestListTasksMergedAboveFiled(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	m1, _ := store.CreateTask("testproj", "Merged 1", "B", "D", "", "")
	m2, _ := store.CreateTask("testproj", "Merged 2", "B", "D", "", "")
	f, _ := store.CreateTask("testproj", "Filed", "B", "D", "", "")

	store.UpdateTaskStatus(m1.ID, "merged")
	store.UpdateTaskStatus(m2.ID, "merged")
	store.UpdateTaskStatus(f.ID, "filed")

	now := time.Now().Unix()
	stamps := map[int64]int64{m1.ID: now - 3*24*60*60, m2.ID: now - 24*60*60, f.ID: now}
	for id, at := range stamps {
		if _, err := store.db.Exec(`UPDATE tasks SET changed_status_at = ? WHERE id = ?`, at, id); err != nil {
			t.Fatalf("stamp task %d: %v", id, err)
		}
	}

	tasks, err := store.ListTasks("testproj", "", "", false)
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	if len(tasks) != 3 {
		t.Fatalf("expected 3 tasks, got %d", len(tasks))
	}
	if tasks[0].ID != m1.ID || tasks[1].ID != m2.ID || tasks[2].ID != f.ID {
		t.Errorf("older merged tasks should list above the fresh filed task: %v", tasks)
	}

	tasks, err = store.ListTasks("testproj", "merged", "", false)
	if err != nil {
		t.Fatalf("ListTasks merged filter: %v", err)
	}
	if len(tasks) != 2 || tasks[0].ID != m1.ID || tasks[1].ID != m2.ID {
		t.Errorf("filtered merged result should stay time-ordered: %v", tasks)
	}
}

func TestListTasksTiebreakerIDAsc(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	t1, _ := store.CreateTask("testproj", "Task 1", "B", "D", "", "")
	t2, _ := store.CreateTask("testproj", "Task 2", "B", "D", "", "")
	t3, _ := store.CreateTask("testproj", "Task 3", "B", "D", "", "")

	now := time.Now().Unix()
	_, err := store.db.Exec(`UPDATE tasks SET changed_status_at = ?`, now)
	if err != nil {
		t.Fatalf("stamp all: %v", err)
	}

	tasks, err := store.ListTasks("testproj", "", "", false)
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	if len(tasks) != 3 {
		t.Fatalf("expected 3 tasks")
	}
	if tasks[0].ID != t1.ID || tasks[1].ID != t2.ID || tasks[2].ID != t3.ID {
		t.Errorf("ties should break by id ASC: %v", tasks)
	}
}

func TestUpdateTaskFieldsTitle(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Old Title", "Brief", "Desc", "", "")

	newTitle := "New Title"
	err := store.UpdateTaskFields(created.ID, &newTitle, nil, nil, nil)
	if err != nil {
		t.Fatalf("UpdateTaskFields: %v", err)
	}

	task, _ := store.GetTaskByID(created.ID)
	if task.Title != "New Title" {
		t.Errorf("title not updated: %q", task.Title)
	}
	if task.Slug != "new-title" {
		t.Errorf("slug not reslugged: %q", task.Slug)
	}
}

func TestUpdateTaskFieldsTitleCollision(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	_, _ = store.CreateTask("testproj", "Task One", "B", "D", "", "")
	t2, _ := store.CreateTask("testproj", "Task Two", "B", "D", "", "")

	newTitle := "Task One"
	err := store.UpdateTaskFields(t2.ID, &newTitle, nil, nil, nil)
	if err == nil {
		t.Fatal("expected duplicate slug error")
	}
	if !strings.Contains(err.Error(), "duplicate slug") {
		t.Errorf("wrong error: %v", err)
	}
}

func TestUpdateTaskFieldsTitleFallbackToUUID(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Valid Title", "B", "D", "", "")

	newTitle := "🎉🎊"
	err := store.UpdateTaskFields(created.ID, &newTitle, nil, nil, nil)
	if err != nil {
		t.Fatalf("UpdateTaskFields: %v", err)
	}

	task, _ := store.GetTaskByID(created.ID)
	if task.Slug != task.UUID {
		t.Errorf("slug should fall back to uuid: got %q, want %q", task.Slug, task.UUID)
	}
}

func TestUpdateTaskFieldsBrief(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Title", "Old Brief", "Desc", "", "")

	newBrief := "New Brief"
	err := store.UpdateTaskFields(created.ID, nil, &newBrief, nil, nil)
	if err != nil {
		t.Fatalf("UpdateTaskFields: %v", err)
	}

	task, _ := store.GetTaskByID(created.ID)
	if task.Brief != "New Brief" {
		t.Errorf("brief not updated: %q", task.Brief)
	}
}

func TestUpdateTaskFieldsEffort(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Title", "Brief", "Desc", "medium", "")

	newEffort := "high"
	err := store.UpdateTaskFields(created.ID, nil, nil, &newEffort, nil)
	if err != nil {
		t.Fatalf("UpdateTaskFields: %v", err)
	}

	task, _ := store.GetTaskByID(created.ID)
	if task.Effort != "high" {
		t.Errorf("effort not updated: %q", task.Effort)
	}
}

func TestUpdateTaskFieldsEffortCustom(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Title", "Brief", "Desc", "", "")

	custom := "sprint-critical"
	err := store.UpdateTaskFields(created.ID, nil, nil, &custom, nil)
	if err != nil {
		t.Fatalf("UpdateTaskFields: %v", err)
	}

	task, _ := store.GetTaskByID(created.ID)
	if task.Effort != "sprint-critical" {
		t.Errorf("custom effort not stored verbatim: %q", task.Effort)
	}
}

func TestUpdateTaskFieldsEffortReset(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Title", "Brief", "Desc", "high", "")

	empty := ""
	err := store.UpdateTaskFields(created.ID, nil, nil, &empty, nil)
	if err != nil {
		t.Fatalf("UpdateTaskFields: %v", err)
	}

	task, _ := store.GetTaskByID(created.ID)
	if task.Effort != "" {
		t.Errorf("reset effort should store empty, got %q", task.Effort)
	}
	if task.EffectiveEffort() != "low" {
		t.Errorf("reset effort should read low, got %q", task.EffectiveEffort())
	}
}

// priority mirrors effort: built-in and custom values store verbatim, unset
// stays the empty string and reads as low.
func TestCreateTaskPriority(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	builtin, err := store.CreateTask("testproj", "High Task", "B", "D", "", "high")
	if err != nil {
		t.Fatalf("CreateTask (builtin priority): %v", err)
	}
	custom, err := store.CreateTask("testproj", "Custom Task", "B", "D", "", "asap")
	if err != nil {
		t.Fatalf("CreateTask (custom priority): %v", err)
	}
	defaulted, err := store.CreateTask("testproj", "Default Task", "B", "D", "", "")
	if err != nil {
		t.Fatalf("CreateTask (unset priority): %v", err)
	}

	task, _ := store.GetTaskByID(builtin.ID)
	if task.Priority != "high" {
		t.Errorf("builtin priority not stored verbatim: %q", task.Priority)
	}
	task, _ = store.GetTaskByID(custom.ID)
	if task.Priority != "asap" {
		t.Errorf("custom priority not stored verbatim: %q", task.Priority)
	}
	task, _ = store.GetTaskByID(defaulted.ID)
	if task.Priority != "" {
		t.Errorf("task created without priority should store unset, got %q", task.Priority)
	}
	if task.EffectivePriority() != "low" {
		t.Errorf("unset priority should read low, got %q", task.EffectivePriority())
	}
}

func TestUpdateTaskFieldsPriority(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Title", "Brief", "Desc", "", "")

	medium := "medium"
	if err := store.UpdateTaskFields(created.ID, nil, nil, nil, &medium); err != nil {
		t.Fatalf("UpdateTaskFields: %v", err)
	}
	task, _ := store.GetTaskByID(created.ID)
	if task.Priority != "medium" {
		t.Errorf("priority not updated: got %q, want medium", task.Priority)
	}

	empty := ""
	if err := store.UpdateTaskFields(created.ID, nil, nil, nil, &empty); err != nil {
		t.Fatalf("UpdateTaskFields reset: %v", err)
	}
	task, _ = store.GetTaskByID(created.ID)
	if task.Priority != "" {
		t.Errorf("reset priority should store empty, got %q", task.Priority)
	}
	if task.EffectivePriority() != "low" {
		t.Errorf("reset priority should read low, got %q", task.EffectivePriority())
	}
}

func TestUpdateTaskFullDesc(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Title", "Brief", "Old Desc", "", "")

	err := store.UpdateTaskFullDesc(created.ID, "New Full Description")
	if err != nil {
		t.Fatalf("UpdateTaskFullDesc: %v", err)
	}

	task, _ := store.GetTaskByID(created.ID)
	if task.FullDesc != "New Full Description" {
		t.Errorf("full_desc not updated: %q", task.FullDesc)
	}
}

func TestUpdateTaskStatus(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Title", "Brief", "Desc", "", "")

	past := time.Now().Add(-10 * time.Second).Unix()
	_, err := store.db.Exec(`UPDATE tasks SET changed_status_at = ? WHERE id = ?`, past, created.ID)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	err = store.UpdateTaskStatus(created.ID, "implemented")
	if err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	task, _ := store.GetTaskByID(created.ID)
	if task.Status != "implemented" {
		t.Errorf("status not updated: %q", task.Status)
	}
	if task.ChangedStatusAt <= past {
		t.Errorf("changed_status_at not stamped: %d <= %d", task.ChangedStatusAt, past)
	}
}

func TestUpdateTaskStatusAnyTransition(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Title", "Brief", "Desc", "", "")

	store.UpdateTaskStatus(created.ID, "deleted")
	task, _ := store.GetTaskByID(created.ID)
	if task.Status != "deleted" {
		t.Errorf("delete failed: %q", task.Status)
	}

	store.UpdateTaskStatus(created.ID, "filed")
	task, _ = store.GetTaskByID(created.ID)
	if task.Status != "filed" {
		t.Errorf("resurrect failed: %q", task.Status)
	}
}

func TestUpdateTaskBranch(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Title", "Brief", "Desc", "", "")

	err := store.UpdateTaskBranch(created.ID, "feature/my-branch")
	if err != nil {
		t.Fatalf("UpdateTaskBranch: %v", err)
	}

	task, _ := store.GetTaskByID(created.ID)
	if task.Branch != "feature/my-branch" {
		t.Errorf("branch not set: %q", task.Branch)
	}
}

func TestUpdateTaskCommitRoundTrip(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, err := store.CreateTask("testproj", "Commit Task", "Brief", "Desc", "", "")
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	// A fresh task carries no hash on any read path.
	fresh, err := store.GetTaskByID(created.ID)
	if err != nil {
		t.Fatalf("GetTaskByID: %v", err)
	}
	if fresh.CommitHash != "" {
		t.Errorf("fresh task commit hash: got %q, want empty", fresh.CommitHash)
	}
	byRef, err := store.ResolveTaskRef("testproj", fresh.Slug)
	if err != nil {
		t.Fatalf("ResolveTaskRef: %v", err)
	}
	if byRef.CommitHash != "" {
		t.Errorf("fresh task hash via ref: got %q, want empty", byRef.CommitHash)
	}
	listed, err := store.ListTasks("testproj", "", "", false)
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	if len(listed) != 1 || listed[0].CommitHash != "" {
		t.Errorf("fresh task hash via list: got %q, want empty", listed[0].CommitHash)
	}

	const hash = "48d0246abcdef0123456789abcdef0123456789a"
	if err := store.UpdateTaskCommit(created.ID, hash); err != nil {
		t.Fatalf("UpdateTaskCommit: %v", err)
	}

	// The hash survives through every read path.
	got, err := store.GetTaskByID(created.ID)
	if err != nil {
		t.Fatalf("GetTaskByID after commit: %v", err)
	}
	if got.CommitHash != hash {
		t.Errorf("commit hash: got %q, want %q", got.CommitHash, hash)
	}
	byRef, err = store.ResolveTaskRef("testproj", got.Slug)
	if err != nil {
		t.Fatalf("ResolveTaskRef after commit: %v", err)
	}
	if byRef.CommitHash != hash {
		t.Errorf("commit hash via ref: got %q, want %q", byRef.CommitHash, hash)
	}
	listed, err = store.ListTasks("testproj", "", "", false)
	if err != nil {
		t.Fatalf("ListTasks after commit: %v", err)
	}
	if listed[0].CommitHash != hash {
		t.Errorf("commit hash via list: got %q, want %q", listed[0].CommitHash, hash)
	}

	// Branch and commit are independent columns: rebinding a branch without
	// a hash leaves the stored hash alone.
	if err := store.UpdateTaskBranch(created.ID, "feature/other"); err != nil {
		t.Fatalf("UpdateTaskBranch: %v", err)
	}
	got, err = store.GetTaskByID(created.ID)
	if err != nil {
		t.Fatalf("GetTaskByID after branch: %v", err)
	}
	if got.Branch != "feature/other" || got.CommitHash != hash {
		t.Errorf("branch=%q hash=%q, want feature/other and %q", got.Branch, got.CommitHash, hash)
	}
}

func TestRetentionSweepClosedPast14Days(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Title", "Brief", "Full Description", "", "")
	store.UpdateTaskStatus(created.ID, "merged")

	// Manually set changed_status_at to 15 days ago
	past := time.Now().Add(-15 * 24 * time.Hour).Unix()
	_, err := store.db.Exec(`UPDATE tasks SET changed_status_at = ? WHERE id = ?`, past, created.ID)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	pruned, err := store.retentionSweep()
	if err != nil {
		t.Fatalf("retentionSweep: %v", err)
	}
	if pruned != 1 {
		t.Errorf("expected 1 pruned, got %d", pruned)
	}

	task, _ := store.GetTaskByID(created.ID)
	if task.FullDesc != "" {
		t.Errorf("full_desc not cleared: %q", task.FullDesc)
	}
	if task.Brief != "Brief" {
		t.Errorf("brief should be kept: %q", task.Brief)
	}
}

func TestRetentionSweepClosedWithin14Days(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Title", "Brief", "Full Description", "", "")
	store.UpdateTaskStatus(created.ID, "merged")

	pruned, err := store.retentionSweep()
	if err != nil {
		t.Fatalf("retentionSweep: %v", err)
	}
	if pruned != 0 {
		t.Errorf("expected 0 pruned, got %d", pruned)
	}

	task, _ := store.GetTaskByID(created.ID)
	if task.FullDesc != "Full Description" {
		t.Errorf("full_desc should be kept: %q", task.FullDesc)
	}
}

func TestRetentionSweepOpenTasksUntouched(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Title", "Brief", "Full Description", "", "")
	started, _ := store.CreateTask("testproj", "Started", "Brief", "Started Desc", "", "")
	failed, _ := store.CreateTask("testproj", "Failed", "Brief", "Failed Desc", "", "")
	// Keep as filed (open state)
	store.UpdateTaskStatus(started.ID, "started")
	store.UpdateTaskStatus(failed.ID, "failed")

	past := time.Now().Add(-15 * 24 * time.Hour).Unix()
	_, err := store.db.Exec(`UPDATE tasks SET changed_status_at = ? WHERE id IN (?, ?, ?)`, past, created.ID, started.ID, failed.ID)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	pruned, err := store.retentionSweep()
	if err != nil {
		t.Fatalf("retentionSweep: %v", err)
	}
	if pruned != 0 {
		t.Errorf("expected 0 pruned, got %d", pruned)
	}

	task, _ := store.GetTaskByID(created.ID)
	if task.FullDesc != "Full Description" {
		t.Errorf("open task full_desc should be kept: %q", task.FullDesc)
	}
	for _, tc := range []struct {
		id   int64
		desc string
	}{{started.ID, "Started Desc"}, {failed.ID, "Failed Desc"}} {
		task, _ := store.GetTaskByID(tc.id)
		if task.FullDesc != tc.desc {
			t.Errorf("%s task full_desc should be kept: %q", task.Status, task.FullDesc)
		}
	}
}

func TestRetentionSweepIdempotent(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Title", "Brief", "Full Description", "", "")
	store.UpdateTaskStatus(created.ID, "merged")

	past := time.Now().Add(-15 * 24 * time.Hour).Unix()
	_, err := store.db.Exec(`UPDATE tasks SET changed_status_at = ? WHERE id = ?`, past, created.ID)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	pruned1, err := store.retentionSweep()
	if err != nil {
		t.Fatalf("first sweep: %v", err)
	}
	pruned2, err := store.retentionSweep()
	if err != nil {
		t.Fatalf("second sweep: %v", err)
	}

	if pruned1 != 1 {
		t.Errorf("first sweep: expected 1, got %d", pruned1)
	}
	if pruned2 != 0 {
		t.Errorf("second sweep: expected 0, got %d", pruned2)
	}
}

func TestRetentionSweepRunsOnOpenStore(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, _, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Title", "Brief", "Full Description", "", "")
	store.UpdateTaskStatus(created.ID, "merged")
	past := time.Now().Add(-15 * 24 * time.Hour).Unix()
	_, err = store.db.Exec(`UPDATE tasks SET changed_status_at = ? WHERE id = ?`, past, created.ID)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	store.Close()

	store2, pruned, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore second: %v", err)
	}
	defer store2.Close()

	if pruned != 1 {
		t.Errorf("expected 1 pruned on open, got %d", pruned)
	}

	task, _ := store2.GetTaskByID(created.ID)
	if task.FullDesc != "" {
		t.Errorf("full_desc should be cleared: %q", task.FullDesc)
	}
}

func TestPruneTasksExplicit(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Title", "Brief", "Full Description", "", "")

	count, err := store.PruneTasks([]int64{created.ID})
	if err != nil {
		t.Fatalf("PruneTasks: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 pruned, got %d", count)
	}

	count, err = store.PruneTasks([]int64{created.ID})
	if err != nil {
		t.Fatalf("re-PruneTasks: %v", err)
	}
	if count != 0 {
		t.Errorf("re-prune of empty row should count 0, got %d", count)
	}

	task, _ := store.GetTaskByID(created.ID)
	if task.FullDesc != "" {
		t.Errorf("full_desc not cleared: %q", task.FullDesc)
	}
	if task.Brief != "Brief" {
		t.Errorf("brief should be kept: %q", task.Brief)
	}
}

func TestPruneTasksCountsOnlyNonEmptyRows(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	withDesc, err := store.CreateTask("testproj", "With Desc", "Brief", "Full Description", "", "")
	if err != nil {
		t.Fatalf("CreateTask withDesc: %v", err)
	}
	emptyDesc, err := store.CreateTask("testproj", "Empty Desc", "Brief", "", "", "")
	if err != nil {
		t.Fatalf("CreateTask emptyDesc: %v", err)
	}

	count, err := store.PruneTasks([]int64{withDesc.ID, emptyDesc.ID})
	if err != nil {
		t.Fatalf("PruneTasks: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 pruned (only non-empty rows counted), got %d", count)
	}

	count, err = store.PruneTasks([]int64{withDesc.ID, emptyDesc.ID})
	if err != nil {
		t.Fatalf("re-PruneTasks: %v", err)
	}
	if count != 0 {
		t.Errorf("re-prune should count 0, got %d", count)
	}
}

func TestPruneTasksNoArgsRunsSweep(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Title", "Brief", "Full Description", "", "")
	store.UpdateTaskStatus(created.ID, "merged")
	past := time.Now().Add(-15 * 24 * time.Hour).Unix()
	_, err := store.db.Exec(`UPDATE tasks SET changed_status_at = ? WHERE id = ?`, past, created.ID)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	count, err := store.PruneTasks(nil)
	if err != nil {
		t.Fatalf("PruneTasks: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 pruned, got %d", count)
	}
}

func TestGetDistinctEfforts(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	store.CreateTask("testproj", "Task 1", "B", "D", "medium", "")
	store.CreateTask("testproj", "Task 2", "B", "D", "low-effort", "")
	store.CreateTask("testproj", "Task 3", "B", "D", "low", "")
	store.CreateTask("testproj", "Task 4", "B", "D", "medium", "")
	store.CreateTask("testproj", "Task 5", "B", "D", "", "")

	efforts, err := store.GetDistinctEfforts("testproj")
	if err != nil {
		t.Fatalf("GetDistinctEfforts: %v", err)
	}
	if len(efforts) != 3 {
		t.Errorf("expected 3 distinct efforts (unset excluded), got %d: %v", len(efforts), efforts)
	}
	if efforts[0] != "low" || efforts[1] != "low-effort" || efforts[2] != "medium" {
		t.Errorf("unexpected efforts (want sorted): %v", efforts)
	}
}

func TestGetDistinctPriorities(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	store.CreateTask("testproj", "Task 1", "B", "D", "", "medium")
	store.CreateTask("testproj", "Task 2", "B", "D", "", "asap")
	store.CreateTask("testproj", "Task 3", "B", "D", "", "low")
	store.CreateTask("testproj", "Task 4", "B", "D", "", "medium")
	store.CreateTask("testproj", "Task 5", "B", "D", "", "")

	priorities, err := store.GetDistinctPriorities("testproj")
	if err != nil {
		t.Fatalf("GetDistinctPriorities: %v", err)
	}
	if len(priorities) != 3 {
		t.Errorf("expected 3 distinct priorities (unset excluded), got %d: %v", len(priorities), priorities)
	}
	if priorities[0] != "asap" || priorities[1] != "low" || priorities[2] != "medium" {
		t.Errorf("unexpected priorities (want sorted): %v", priorities)
	}
}

func TestOpenStoreMigratesPreEffortSchema(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "legacy.db")

	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	_, err = raw.Exec(`
		CREATE TABLE projects (
			name      TEXT PRIMARY KEY,
			repo_path TEXT NOT NULL DEFAULT ''
		);
		CREATE TABLE tasks (
			id                INTEGER PRIMARY KEY,
			uuid              TEXT NOT NULL,
			project           TEXT NOT NULL REFERENCES projects(name),
			slug              TEXT NOT NULL,
			title             TEXT NOT NULL,
			brief             TEXT NOT NULL DEFAULT '',
			full_desc         TEXT NOT NULL DEFAULT '',
			status            TEXT NOT NULL DEFAULT 'filed',
			branch            TEXT,
			date_filed        INTEGER NOT NULL,
			changed_status_at INTEGER NOT NULL,
			group_path        TEXT NOT NULL DEFAULT ''
		);
		CREATE UNIQUE INDEX idx_tasks_project_slug ON tasks(project, slug);
	`)
	if err != nil {
		t.Fatalf("legacy schema: %v", err)
	}
	now := time.Now().Unix()
	if _, err := raw.Exec(`INSERT INTO projects (name, repo_path) VALUES ('legacy', '/path/legacy')`); err != nil {
		t.Fatalf("insert legacy project: %v", err)
	}
	if _, err := raw.Exec(`INSERT INTO tasks (uuid, project, slug, title, brief, full_desc, status, date_filed, changed_status_at, group_path)
		VALUES ('aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee', 'legacy', 'old-task', 'Old Task', 'Brief', 'Desc', 'filed', ?, ?, 'old/group')`, now, now); err != nil {
		t.Fatalf("insert legacy task: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("close legacy db: %v", err)
	}

	st, pruned, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore on pre-effort db: %v", err)
	}
	defer st.Close()
	if pruned != 0 {
		t.Errorf("open task should survive migration, pruned %d", pruned)
	}

	columns := make(map[string]bool)
	rows, err := st.db.Query(`PRAGMA table_info(tasks)`)
	if err != nil {
		t.Fatalf("table_info: %v", err)
	}
	for rows.Next() {
		var cid, notNull, pk int
		var name, ctype string
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			t.Fatalf("scan table_info: %v", err)
		}
		columns[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("table_info rows: %v", err)
	}
	rows.Close()

	if !columns["effort"] {
		t.Errorf("effort column missing after migration: %v", columns)
	}
	if columns["group_path"] {
		t.Errorf("group_path column should be dropped after migration: %v", columns)
	}

	task, err := st.GetTaskByID(1)
	if err != nil {
		t.Fatalf("GetTaskByID after migration: %v", err)
	}
	if task.Effort != "" {
		t.Errorf("migrated task effort should stay unset, got %q", task.Effort)
	}
	if task.EffectiveEffort() != "low" {
		t.Errorf("migrated task should read low, got %q", task.EffectiveEffort())
	}
}

func TestOpenStoreMigratesPreCommitHashSchema(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "legacy.db")

	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	// The schema as it existed before commit_hash was introduced: effort is
	// present, commit_hash is not.
	_, err = raw.Exec(`
		CREATE TABLE projects (
			name      TEXT PRIMARY KEY,
			repo_path TEXT NOT NULL DEFAULT ''
		);
		CREATE TABLE tasks (
			id                INTEGER PRIMARY KEY,
			uuid              TEXT NOT NULL,
			project           TEXT NOT NULL REFERENCES projects(name),
			slug              TEXT NOT NULL,
			title             TEXT NOT NULL,
			brief             TEXT NOT NULL DEFAULT '',
			full_desc         TEXT NOT NULL DEFAULT '',
			status            TEXT NOT NULL DEFAULT 'filed',
			branch            TEXT,
			date_filed        INTEGER NOT NULL,
			changed_status_at INTEGER NOT NULL,
			effort            TEXT NOT NULL DEFAULT ''
		);
		CREATE UNIQUE INDEX idx_tasks_project_slug ON tasks(project, slug);
	`)
	if err != nil {
		t.Fatalf("legacy schema: %v", err)
	}
	now := time.Now().Unix()
	if _, err := raw.Exec(`INSERT INTO projects (name, repo_path) VALUES ('legacy', '/path/legacy')`); err != nil {
		t.Fatalf("insert legacy project: %v", err)
	}
	if _, err := raw.Exec(`INSERT INTO tasks (uuid, project, slug, title, brief, full_desc, status, branch, date_filed, changed_status_at, effort)
		VALUES ('aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee', 'legacy', 'old-task', 'Old Task', 'Brief', 'Desc', 'implemented', 'feat/old', ?, ?, 'high')`, now, now); err != nil {
		t.Fatalf("insert legacy task: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("close legacy db: %v", err)
	}

	st, _, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore on pre-commit-hash db: %v", err)
	}

	columns := make(map[string]bool)
	rows, err := st.db.Query(`PRAGMA table_info(tasks)`)
	if err != nil {
		t.Fatalf("table_info: %v", err)
	}
	for rows.Next() {
		var cid, notNull, pk int
		var name, ctype string
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			t.Fatalf("scan table_info: %v", err)
		}
		columns[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("table_info rows: %v", err)
	}
	rows.Close()
	st.Close()

	if !columns["commit_hash"] {
		t.Errorf("commit_hash column missing after migration: %v", columns)
	}
	if !columns["effort"] {
		t.Errorf("effort column should survive migration: %v", columns)
	}

	// Re-opening the migrated database is a no-op, not a duplicate ALTER.
	st2, _, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("re-open migrated db: %v", err)
	}
	defer st2.Close()

	task, err := st2.GetTaskByID(1)
	if err != nil {
		t.Fatalf("GetTaskByID after migration: %v", err)
	}
	if task.CommitHash != "" {
		t.Errorf("migrated task commit hash should read empty, got %q", task.CommitHash)
	}
	if task.Branch != "feat/old" {
		t.Errorf("migrated task branch should survive: got %q", task.Branch)
	}

	const hash = "48d0246abcdef0123456789abcdef0123456789a"
	if err := st2.UpdateTaskCommit(task.ID, hash); err != nil {
		t.Fatalf("UpdateTaskCommit after migration: %v", err)
	}
	task, err = st2.GetTaskByID(task.ID)
	if err != nil {
		t.Fatalf("GetTaskByID after write: %v", err)
	}
	if task.CommitHash != hash {
		t.Errorf("commit hash round-trip after migration: got %q, want %q", task.CommitHash, hash)
	}
}

// A database from before priority existed gains the column on open, existing
// rows read unset (effective low), and re-opening stays a no-op.
func TestOpenStoreMigratesPrePrioritySchema(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "legacy.db")

	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	// The schema as it existed before priority was introduced: effort is
	// present, priority is not.
	_, err = raw.Exec(`
		CREATE TABLE projects (
			name      TEXT PRIMARY KEY,
			repo_path TEXT NOT NULL DEFAULT ''
		);
		CREATE TABLE tasks (
			id                INTEGER PRIMARY KEY,
			uuid              TEXT NOT NULL,
			project           TEXT NOT NULL REFERENCES projects(name),
			slug              TEXT NOT NULL,
			title             TEXT NOT NULL,
			brief             TEXT NOT NULL DEFAULT '',
			full_desc         TEXT NOT NULL DEFAULT '',
			status            TEXT NOT NULL DEFAULT 'filed',
			branch            TEXT,
			date_filed        INTEGER NOT NULL,
			changed_status_at INTEGER NOT NULL,
			effort            TEXT NOT NULL DEFAULT ''
		);
		CREATE UNIQUE INDEX idx_tasks_project_slug ON tasks(project, slug);
	`)
	if err != nil {
		t.Fatalf("legacy schema: %v", err)
	}
	now := time.Now().Unix()
	if _, err := raw.Exec(`INSERT INTO projects (name, repo_path) VALUES ('legacy', '/path/legacy')`); err != nil {
		t.Fatalf("insert legacy project: %v", err)
	}
	if _, err := raw.Exec(`INSERT INTO tasks (uuid, project, slug, title, brief, full_desc, status, date_filed, changed_status_at, effort)
		VALUES ('aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee', 'legacy', 'old-task', 'Old Task', 'Brief', 'Desc', 'filed', ?, ?, 'high')`, now, now); err != nil {
		t.Fatalf("insert legacy task: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("close legacy db: %v", err)
	}

	st, _, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore on pre-priority db: %v", err)
	}
	defer st.Close()

	columns := make(map[string]bool)
	rows, err := st.db.Query(`PRAGMA table_info(tasks)`)
	if err != nil {
		t.Fatalf("table_info: %v", err)
	}
	for rows.Next() {
		var cid, notNull, pk int
		var name, ctype string
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			t.Fatalf("scan table_info: %v", err)
		}
		columns[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("table_info rows: %v", err)
	}
	rows.Close()

	if !columns["priority"] {
		t.Errorf("priority column missing after migration: %v", columns)
	}
	if !columns["effort"] {
		t.Errorf("effort column should survive migration: %v", columns)
	}

	task, err := st.GetTaskByID(1)
	if err != nil {
		t.Fatalf("GetTaskByID after migration: %v", err)
	}
	if task.Priority != "" {
		t.Errorf("migrated task priority should stay unset, got %q", task.Priority)
	}
	if task.EffectivePriority() != "low" {
		t.Errorf("migrated task should read low, got %q", task.EffectivePriority())
	}

	// Re-opening the migrated database is a no-op, not a duplicate ALTER.
	st2, _, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("re-open migrated db: %v", err)
	}
	defer st2.Close()
}

func TestGetProjectTaskCounts(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	store.CreateTask("testproj", "Task 1", "B", "D", "", "")
	store.CreateTask("testproj", "Task 2", "B", "D", "", "")
	t3, _ := store.CreateTask("testproj", "Task 3", "B", "D", "", "")
	t4, _ := store.CreateTask("testproj", "Task 4", "B", "D", "", "")

	store.UpdateTaskStatus(t3.ID, "merged")
	store.UpdateTaskStatus(t4.ID, "deleted")

	open, closed, err := store.GetProjectTaskCounts("testproj")
	if err != nil {
		t.Fatalf("GetProjectTaskCounts: %v", err)
	}
	if open != 2 {
		t.Errorf("open: got %d, want 2", open)
	}
	if closed != 2 {
		t.Errorf("closed: got %d, want 2", closed)
	}
}

func TestGetProjectTaskCountsStartedFailed(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	t1, _ := store.CreateTask("testproj", "Task 1", "B", "D", "", "")
	t2, _ := store.CreateTask("testproj", "Task 2", "B", "D", "", "")
	t3, _ := store.CreateTask("testproj", "Task 3", "B", "D", "", "")
	t4, _ := store.CreateTask("testproj", "Task 4", "B", "D", "", "")

	store.UpdateTaskStatus(t1.ID, "started")
	store.UpdateTaskStatus(t2.ID, "failed")
	store.UpdateTaskStatus(t3.ID, "merged")
	store.UpdateTaskStatus(t4.ID, "filed")

	t4Task, _ := store.GetTaskByID(t4.ID)
	if t4Task.Status != "filed" {
		t.Errorf("t4 status: got %q, want %q", t4Task.Status, "filed")
	}

	open, closed, err := store.GetProjectTaskCounts("testproj")
	if err != nil {
		t.Fatalf("GetProjectTaskCounts: %v", err)
	}
	if open != 3 {
		t.Errorf("open: got %d, want 3 (filed, started, failed)", open)
	}
	if closed != 1 {
		t.Errorf("closed: got %d, want 1", closed)
	}
}

func TestGetProjectTaskCountsUndefined(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")
	t1, _ := store.CreateTask("testproj", "Task 1", "B", "D", "", "")
	t2, _ := store.CreateTask("testproj", "Task 2", "B", "D", "", "")
	t3, _ := store.CreateTask("testproj", "Task 3", "B", "D", "", "")
	t4, _ := store.CreateTask("testproj", "Task 4", "B", "D", "", "")
	t5, _ := store.CreateTask("testproj", "Task 5", "B", "D", "", "")

	store.UpdateTaskStatus(t1.ID, "started")
	store.UpdateTaskStatus(t2.ID, "failed")
	store.UpdateTaskStatus(t3.ID, "undefined")
	store.UpdateTaskStatus(t4.ID, "merged")
	store.UpdateTaskStatus(t5.ID, "filed")

	t5Task, _ := store.GetTaskByID(t5.ID)
	if t5Task.Status != "filed" {
		t.Errorf("t5 status: got %q, want %q", t5Task.Status, "filed")
	}

	open, closed, err := store.GetProjectTaskCounts("testproj")
	if err != nil {
		t.Fatalf("GetProjectTaskCounts: %v", err)
	}
	// open: filed, started, failed, undefined = 4
	if open != 4 {
		t.Errorf("open: got %d, want 4 (filed, started, failed, undefined)", open)
	}
	// closed: merged = 1
	if closed != 1 {
		t.Errorf("closed: got %d, want 1", closed)
	}
}

func TestGetProjectRepoPath(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")

	path, err := store.GetProjectRepoPath("testproj")
	if err != nil {
		t.Fatalf("GetProjectRepoPath: %v", err)
	}
	if path != "/path/to/repo" {
		t.Errorf("got %q, want %q", path, "/path/to/repo")
	}
}

func TestGetProjectRepoPathEmpty(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("nonrepo", "")

	_, err := store.GetProjectRepoPath("nonrepo")
	if err == nil {
		t.Fatal("expected error for empty repo_path")
	}
	if !strings.Contains(err.Error(), "no repo registered for project") {
		t.Errorf("wrong error: %v", err)
	}
}

func TestOpenStoreReadOnly(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, _, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	store.RegisterProject("testproj", "/path/to/repo")
	store.CreateTask("testproj", "Title", "Brief", "Desc", "", "")
	store.Close()

	roStore, err := OpenStoreReadOnly(dbPath)
	if err != nil {
		t.Fatalf("OpenStoreReadOnly: %v", err)
	}
	defer roStore.Close()

	tasks, err := roStore.ListTasks("testproj", "", "", false)
	if err != nil {
		t.Fatalf("ListTasks on readonly: %v", err)
	}
	if len(tasks) != 1 {
		t.Errorf("expected 1 task, got %d", len(tasks))
	}
}

func TestSlugify(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"Simple Title", "simple-title"},
		{"UPPERCASE", "uppercase"},
		{"Title with  spaces", "title-with-spaces"},
		{"Special!@#$Chars", "specialchars"},
		{"---leading-dashes---", "leading-dashes"},
		{"trailing-dashes---", "trailing-dashes"},
		{strings.Repeat("a", 70), strings.Repeat("a", 64)},
		{"🎉🎊", ""},
		{"Mixed 测试 Title", "mixed-title"},
		{"123 Numbers 456", "123-numbers-456"},
		{"", ""},
	}

	for _, tc := range tests {
		result := slugify(tc.input)
		if result != tc.expected {
			t.Errorf("slugify(%q) = %q, want %q", tc.input, result, tc.expected)
		}
	}
}

func TestGenerateUUID(t *testing.T) {
	uuid1 := generateUUID()
	uuid2 := generateUUID()

	if uuid1 == "" || uuid2 == "" {
		t.Fatal("uuid should not be empty")
	}
	if uuid1 == uuid2 {
		t.Error("uuids should be unique")
	}
	if len(uuid1) != 36 || len(uuid2) != 36 {
		t.Errorf("uuid length: %d, %d", len(uuid1), len(uuid2))
	}
	parts1 := strings.Split(uuid1, "-")
	parts2 := strings.Split(uuid2, "-")
	if len(parts1) != 5 || len(parts2) != 5 {
		t.Errorf("uuid format: %s, %s", uuid1, uuid2)
	}
}

func TestConcurrentStoreAccess(t *testing.T) {
	store, _ := newTestStore(t)
	defer store.Close()

	store.RegisterProject("testproj", "/path/to/repo")

	done := make(chan bool, 10)
	for i := 0; i < 10; i++ {
		go func(n int) {
			title := fmt.Sprintf("Task %d", n)
			_, err := store.CreateTask("testproj", title, "B", "D", "", "")
			if err != nil {
				t.Errorf("CreateTask %d: %v", n, err)
			}
			done <- true
		}(i)
	}

	for i := 0; i < 10; i++ {
		<-done
	}

	tasks, err := store.ListTasks("testproj", "", "", false)
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	if len(tasks) != 10 {
		t.Errorf("expected 10 tasks, got %d", len(tasks))
	}
}
