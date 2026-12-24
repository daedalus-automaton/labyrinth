package render_test

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/daedalus-garage/labyrinth/internal/git"
	"github.com/daedalus-garage/labyrinth/internal/grade"
	"github.com/daedalus-garage/labyrinth/internal/render"
	"github.com/daedalus-garage/labyrinth/internal/store"
)

func TestFormatTime(t *testing.T) {
	ts := time.Date(2026, 12, 19, 14, 30, 0, 0, time.Local).Unix()
	result := render.FormatTime(ts)
	expected := "2026-12-19 14:30"
	if result != expected {
		t.Errorf("render.FormatTime(%d) = %q, want %q", ts, result, expected)
	}
}

func TestRenderListTable(t *testing.T) {
	tasks := []*store.Task{
		{ID: 1, Status: "filed", Effort: "high", Slug: "task-one", ChangedStatusAt: time.Date(2026, 1, 1, 10, 0, 0, 0, time.Local).Unix()},
		{ID: 2, Status: "implemented", Effort: "", Slug: "task-two", ChangedStatusAt: time.Date(2026, 1, 2, 11, 0, 0, 0, time.Local).Unix()},
	}

	var buf bytes.Buffer
	render.RenderListTable(tasks, &buf, false, false)
	output := buf.String()

	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) != 3 {
		t.Errorf("expected 3 lines (header + 2 rows), got %d: %s", len(lines), output)
	}

	if !strings.Contains(lines[0], "ID") || !strings.Contains(lines[0], "STATUS") || !strings.Contains(lines[0], "EFFORT") || !strings.Contains(lines[0], "PRIORITY") || !strings.Contains(lines[0], "SLUG") || !strings.Contains(lines[0], "CHANGED") {
		t.Errorf("header missing columns: %s", lines[0])
	}

	if !strings.Contains(lines[1], "1") || !strings.Contains(lines[1], "filed") || !strings.Contains(lines[1], "task-one") || !strings.Contains(lines[1], "high") {
		t.Errorf("row 1 missing data: %s", lines[1])
	}
	if !strings.Contains(lines[2], "2") || !strings.Contains(lines[2], "implemented") || !strings.Contains(lines[2], "task-two") {
		t.Errorf("row 2 missing data: %s", lines[2])
	}
	if !strings.Contains(lines[2], "low") {
		t.Errorf("unset effort should render as low: %s", lines[2])
	}
}

// PRIORITY sits immediately after EFFORT on the default face: unset priority
// renders as low, custom values verbatim.
func TestRenderListTablePriorityColumn(t *testing.T) {
	tasks := []*store.Task{
		{ID: 1, Status: "filed", Priority: "urgent", Slug: "task-urgent", ChangedStatusAt: time.Date(2026, 1, 1, 10, 0, 0, 0, time.Local).Unix()},
		{ID: 2, Status: "filed", Slug: "task-unset", ChangedStatusAt: time.Date(2026, 1, 2, 11, 0, 0, 0, time.Local).Unix()},
	}

	var buf bytes.Buffer
	render.RenderListTable(tasks, &buf, false, false)
	output := buf.String()

	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines (header + 2 rows), got %d: %s", len(lines), output)
	}

	cells := func(line string) []string {
		parts := strings.Split(line, "│")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		return parts
	}

	header := cells(lines[0])
	want := []string{"ID", "STATUS", "EFFORT", "PRIORITY", "SLUG", "CHANGED"}
	if !slices.Equal(header, want) {
		t.Errorf("header should be %v (PRIORITY after EFFORT), got %v: %s", want, header, lines[0])
	}

	row := cells(lines[1])
	if row[3] != "urgent" {
		t.Errorf("custom priority cell: got %q, want urgent", row[3])
	}
	row = cells(lines[2])
	if row[3] != "low" {
		t.Errorf("unset priority cell should render as low: got %q", row[3])
	}
}

// BRANCH and COMMIT render only behind the gated arg: with showBranch the
// table carries both columns (short hash, "-" when unset).
func TestRenderListTableBranchCommitColumns(t *testing.T) {
	fullHash := "48d0246abcdef0123456789abcdef0123456789a"
	tasks := []*store.Task{
		{ID: 1, Status: "implemented", Slug: "bound-task", Branch: "feature/bound", CommitHash: fullHash, ChangedStatusAt: time.Date(2026, 1, 1, 10, 0, 0, 0, time.Local).Unix()},
		{ID: 2, Status: "filed", Slug: "bare-task", ChangedStatusAt: time.Date(2026, 1, 2, 11, 0, 0, 0, time.Local).Unix()},
	}

	var buf bytes.Buffer
	render.RenderListTable(tasks, &buf, false, true)
	output := buf.String()

	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines (header + 2 rows), got %d: %s", len(lines), output)
	}
	if !strings.Contains(lines[0], "BRANCH") || !strings.Contains(lines[0], "COMMIT") {
		t.Errorf("header missing BRANCH/COMMIT columns: %s", lines[0])
	}

	cells := func(line string) []string {
		parts := strings.Split(line, "│")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		return parts
	}

	bound := cells(lines[1])
	if len(bound) != 8 {
		t.Fatalf("expected 8 columns, got %d: %s", len(bound), lines[1])
	}
	if bound[6] != "feature/bound" {
		t.Errorf("branch cell: got %q, want feature/bound", bound[6])
	}
	if bound[7] != fullHash[:7] {
		t.Errorf("commit cell: got %q, want short hash %q", bound[7], fullHash[:7])
	}
	if strings.Contains(output, fullHash[7:]) {
		t.Errorf("full hash should not appear; commit column shows the short form: %s", output)
	}

	bare := cells(lines[2])
	if len(bare) != 8 {
		t.Fatalf("expected 8 columns, got %d: %s", len(bare), lines[2])
	}
	if bare[6] != "-" || bare[7] != "-" {
		t.Errorf("unset branch/commit cells: got %q/%q, want -/-", bare[6], bare[7])
	}
}

// The default list face keeps its pre-branch column set: BRANCH and COMMIT
// appear only behind the gated arg, even for tasks carrying branch and hash
// values.
func TestRenderListTableDefaultOmitsBranchCommit(t *testing.T) {
	fullHash := "48d0246abcdef0123456789abcdef0123456789a"
	tasks := []*store.Task{
		{ID: 1, Status: "implemented", Slug: "bound-task", Branch: "feature/bound", CommitHash: fullHash, ChangedStatusAt: time.Date(2026, 1, 1, 10, 0, 0, 0, time.Local).Unix()},
		{ID: 2, Status: "filed", Slug: "bare-task", ChangedStatusAt: time.Date(2026, 1, 2, 11, 0, 0, 0, time.Local).Unix()},
	}

	var buf bytes.Buffer
	render.RenderListTable(tasks, &buf, false, false)
	output := buf.String()

	lines := strings.Split(strings.TrimSpace(output), "\n")
	header := lines[0]
	for _, col := range []string{"ID", "STATUS", "EFFORT", "PRIORITY", "SLUG", "CHANGED"} {
		if !strings.Contains(header, col) {
			t.Errorf("default header missing %q: %s", col, header)
		}
	}
	if strings.Contains(header, "BRANCH") || strings.Contains(header, "COMMIT") {
		t.Errorf("default header must not carry BRANCH/COMMIT without the gated arg: %s", header)
	}
	if strings.Contains(output, "feature/bound") || strings.Contains(output, fullHash[:7]) {
		t.Errorf("default table must not render branch or commit values: %s", output)
	}
	for _, line := range lines {
		if n := strings.Count(line, "│"); n != 5 {
			t.Errorf("default row should have 6 columns, got %d separators: %s", n, line)
		}
	}
}

func TestRenderListTableNonTerminalWriterUncapped(t *testing.T) {
	longEffort := strings.Repeat("very-long-effort-value/", 5)
	tasks := []*store.Task{
		{ID: 1, Status: "filed", Effort: longEffort, Slug: "task-one", ChangedStatusAt: time.Date(2026, 1, 1, 10, 0, 0, 0, time.Local).Unix()},
	}

	var buf bytes.Buffer
	render.RenderListTable(tasks, &buf, true, false)
	output := buf.String()

	if strings.Contains(output, "…") {
		t.Errorf("non-terminal writer should not be width-capped even with isTTY: %s", output)
	}
	if !strings.Contains(output, longEffort) {
		t.Errorf("long custom effort should be intact on a non-terminal writer: %s", output)
	}
}

func TestRenderProjectsTable(t *testing.T) {
	projects := []store.Project{
		{Name: "proj-a", RepoPath: "/path/a"},
		{Name: "proj-b", RepoPath: "/path/b"},
	}
	counts := map[string][2]int{
		"proj-a": {3, 2},
		"proj-b": {1, 0},
	}

	var buf bytes.Buffer
	render.RenderProjectsTable(projects, counts, &buf, false)
	output := buf.String()

	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) != 3 {
		t.Errorf("expected 3 lines, got %d: %s", len(lines), output)
	}

	if !strings.Contains(lines[0], "PROJECT") || !strings.Contains(lines[0], "OPEN") || !strings.Contains(lines[0], "CLOSED") {
		t.Errorf("header missing columns: %s", lines[0])
	}

	if !strings.Contains(lines[1], "proj-a") || !strings.Contains(lines[1], "3") || !strings.Contains(lines[1], "2") {
		t.Errorf("row 1 missing data: %s", lines[1])
	}
	if !strings.Contains(lines[2], "proj-b") || !strings.Contains(lines[2], "1") || !strings.Contains(lines[2], "0") {
		t.Errorf("row 2 missing data: %s", lines[2])
	}
}

func TestRenderShow(t *testing.T) {
	task := &store.Task{
		ID:              1,
		UUID:            "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		Project:         "testproj",
		Slug:            "test-task",
		Title:           "Test Task",
		Brief:           "Brief description",
		FullDesc:        "Full description\nwith multiple lines",
		Status:          "filed",
		Branch:          "feature/test",
		DateFiled:       time.Date(2026, 1, 1, 10, 0, 0, 0, time.Local).Unix(),
		ChangedStatusAt: time.Date(2026, 1, 2, 11, 0, 0, 0, time.Local).Unix(),
		Effort:          "high",
	}

	var buf bytes.Buffer
	render.RenderShow(task, &buf)
	output := buf.String()

	expectedFields := []string{
		"id               :",
		"uuid             :",
		"project          :",
		"slug             :",
		"title            :",
		"brief            :",
		"full_desc        :",
		"status           :",
		"branch           :",
		"commit_hash      :",
		"date_filed       :",
		"changed_status_at:",
		"effort           :",
		"priority         :",
	}
	for _, field := range expectedFields {
		if !strings.Contains(output, field) {
			t.Errorf("missing field %q in output: %s", field, output)
		}
	}
}

func TestRenderBranches(t *testing.T) {
	branches := []git.RefInfo{
		{Name: "master", SHA: "abc123"},
		{Name: "feature/one", SHA: "def456"},
		{Name: "feature/two", SHA: "ghi789"},
	}
	taskMap := map[string]*store.Task{
		"feature/one": {Slug: "task-one", Status: "implemented"},
	}

	var buf bytes.Buffer
	render.RenderBranches(branches, taskMap, &buf, false)
	output := buf.String()

	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) != 4 {
		t.Errorf("expected 4 lines, got %d: %s", len(lines), output)
	}

	if !strings.Contains(lines[0], "BRANCH") || !strings.Contains(lines[0], "TASK") || !strings.Contains(lines[0], "STATUS") {
		t.Errorf("header missing columns: %s", lines[0])
	}

	if !strings.Contains(lines[1], "master") {
		t.Errorf("row 1 missing branch: %s", lines[1])
	}
	if strings.Contains(lines[1], "task-one") {
		t.Errorf("master should have no bound task: %s", lines[1])
	}
	if !strings.Contains(lines[2], "feature/one") || !strings.Contains(lines[2], "task-one") || !strings.Contains(lines[2], "implemented") {
		t.Errorf("row 2 missing data: %s", lines[2])
	}
	if !strings.Contains(lines[3], "feature/two") {
		t.Errorf("row 3 missing data: %s", lines[3])
	}
}

func TestRenderGrade(t *testing.T) {
	results := []grade.GradeResult{
		{TaskSlug: "task-one", Branch: "feature/one", Merged: true, Message: "merged", TipSHA: "abc123", BaseSHA: "def456"},
		{TaskSlug: "task-two", Branch: "feature/two", Merged: false, Message: "not merged", TipSHA: "ghi789", BaseSHA: "def456"},
	}

	var buf bytes.Buffer
	render.RenderGrade(results, &buf, false)
	output := buf.String()

	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) != 3 {
		t.Errorf("expected 3 lines, got %d: %s", len(lines), output)
	}

	if !strings.Contains(lines[0], "TASK") || !strings.Contains(lines[0], "BRANCH") || !strings.Contains(lines[0], "STATUS") || !strings.Contains(lines[0], "MESSAGE") {
		t.Errorf("header missing columns: %s", lines[0])
	}

	if !strings.Contains(lines[1], "task-one") || !strings.Contains(lines[1], "merged") {
		t.Errorf("row 1 missing data: %s", lines[1])
	}
	if !strings.Contains(lines[2], "task-two") || !strings.Contains(lines[2], "not-merged") {
		t.Errorf("row 2 missing data: %s", lines[2])
	}
}

func TestToJSONList(t *testing.T) {
	tasks := []*store.Task{
		{ID: 1, UUID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", Project: "testproj", Slug: "task-one", Title: "Task One", Brief: "Brief", FullDesc: "Desc", Status: "filed", Branch: "", CommitHash: "48d0246abcdef0123456789abcdef0123456789a", DateFiled: 1000, ChangedStatusAt: 2000, Effort: "high", Priority: "urgent-p1"},
	}

	data, err := render.ToJSONList(tasks, false)
	if err != nil {
		t.Fatalf("ToJSONList: %v", err)
	}

	var result []map[string]interface{}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if len(result) != 1 {
		t.Fatalf("expected 1 task, got %d", len(result))
	}
	if result[0]["id"] != float64(1) {
		t.Errorf("id: got %v, want 1", result[0]["id"])
	}
	if result[0]["slug"] != "task-one" {
		t.Errorf("slug: got %v, want task-one", result[0]["slug"])
	}
	if result[0]["status"] != "filed" {
		t.Errorf("status: got %v, want filed", result[0]["status"])
	}
	if result[0]["effort"] != "high" {
		t.Errorf("effort: got %v, want high", result[0]["effort"])
	}
	if result[0]["priority"] != "urgent-p1" {
		t.Errorf("priority: got %v, want urgent-p1", result[0]["priority"])
	}
	if _, ok := result[0]["group_path"]; ok {
		t.Errorf("group_path should not appear in json output: %v", result[0])
	}
	if _, ok := result[0]["commit_hash"]; ok {
		t.Errorf("commit_hash is gated behind -b and must not appear in default list json: %v", result[0])
	}
	if _, ok := result[0]["branch"]; !ok {
		t.Errorf("branch belongs to the default list json: %v", result[0])
	}
}

func TestToJSONProjects(t *testing.T) {
	projects := []store.Project{
		{Name: "proj-a", RepoPath: "/path/a"},
	}
	counts := map[string][2]int{
		"proj-a": {2, 1},
	}

	data, err := render.ToJSONProjects(projects, counts)
	if err != nil {
		t.Fatalf("ToJSONProjects: %v", err)
	}

	var result []map[string]interface{}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if len(result) != 1 {
		t.Fatalf("expected 1 project, got %d", len(result))
	}
	if result[0]["name"] != "proj-a" {
		t.Errorf("name: got %v, want proj-a", result[0]["name"])
	}
	if result[0]["open"] != float64(2) {
		t.Errorf("open: got %v, want 2", result[0]["open"])
	}
	if result[0]["closed"] != float64(1) {
		t.Errorf("closed: got %v, want 1", result[0]["closed"])
	}
}

func TestToJSONShow(t *testing.T) {
	task := &store.Task{
		ID:              1,
		UUID:            "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		Project:         "testproj",
		Slug:            "task-one",
		Title:           "Task One",
		Brief:           "Brief",
		FullDesc:        "Desc",
		Status:          "filed",
		Branch:          "",
		DateFiled:       1000,
		ChangedStatusAt: 2000,
		Effort:          "",
	}

	data, err := render.ToJSONShow(task)
	if err != nil {
		t.Fatalf("ToJSONShow: %v", err)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if result["id"] != float64(1) {
		t.Errorf("id: got %v, want 1", result["id"])
	}
	if result["uuid"] != "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee" {
		t.Errorf("uuid: got %v", result["uuid"])
	}
	if result["slug"] != "task-one" {
		t.Errorf("slug: got %v, want task-one", result["slug"])
	}
	if result["effort"] != "low" {
		t.Errorf("unset effort should be reported as low: got %v", result["effort"])
	}
	if result["priority"] != "low" {
		t.Errorf("unset priority should be reported as low: got %v", result["priority"])
	}
	if _, ok := result["group_path"]; ok {
		t.Errorf("group_path should not appear in json output: %v", result)
	}
}

func TestToJSONCommitHash(t *testing.T) {
	stored := "48d0246abcdef0123456789abcdef0123456789a"
	tasks := []*store.Task{
		{ID: 1, UUID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", Project: "testproj", Slug: "bound-task", Title: "Bound Task", Brief: "Brief", FullDesc: "Desc", Status: "implemented", Branch: "feature/bound", CommitHash: stored, DateFiled: 1000, ChangedStatusAt: 2000},
		{ID: 2, UUID: "bbbbbbbb-cccc-dddd-eeee-ffffffffffff", Project: "testproj", Slug: "bare-task", Title: "Bare Task", Brief: "Brief", FullDesc: "Desc", Status: "filed", DateFiled: 1000, ChangedStatusAt: 2000},
	}

	listData, err := render.ToJSONList(tasks, true)
	if err != nil {
		t.Fatalf("ToJSONList: %v", err)
	}
	var listResult []map[string]interface{}
	if err := json.Unmarshal(listData, &listResult); err != nil {
		t.Fatalf("unmarshal list: %v", err)
	}
	if len(listResult) != 2 {
		t.Fatalf("expected 2 tasks, got %d", len(listResult))
	}
	if listResult[0]["commit_hash"] != stored {
		t.Errorf("list commit_hash (stored): got %v, want %q", listResult[0]["commit_hash"], stored)
	}
	if listResult[1]["commit_hash"] != "" {
		t.Errorf("list commit_hash (unset): got %v, want empty string", listResult[1]["commit_hash"])
	}

	showData, err := render.ToJSONShow(tasks[0])
	if err != nil {
		t.Fatalf("ToJSONShow: %v", err)
	}
	var showResult map[string]interface{}
	if err := json.Unmarshal(showData, &showResult); err != nil {
		t.Fatalf("unmarshal show: %v", err)
	}
	if showResult["commit_hash"] != stored {
		t.Errorf("show commit_hash: got %v, want %q", showResult["commit_hash"], stored)
	}
}

func TestToJSONGrade(t *testing.T) {
	results := []grade.GradeResult{
		{TaskID: 1, TaskSlug: "task-one", Branch: "feature/one", Merged: true, Message: "merged", TipSHA: "abc123", BaseSHA: "def456"},
	}

	data, err := render.ToJSONGrade(results)
	if err != nil {
		t.Fatalf("ToJSONGrade: %v", err)
	}

	var result []map[string]interface{}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if len(result) != 1 {
		t.Fatalf("expected 1 result, got %d", len(result))
	}
	if result[0]["task_id"] != float64(1) {
		t.Errorf("task_id: got %v, want 1", result[0]["task_id"])
	}
	if result[0]["task_slug"] != "task-one" {
		t.Errorf("task_slug: got %v, want task-one", result[0]["task_slug"])
	}
	if result[0]["merged"] != true {
		t.Errorf("merged: got %v, want true", result[0]["merged"])
	}
}

func TestTableColumnWidths(t *testing.T) {
	cols := []render.TableColumn{
		{Header: "ID", Values: []string{"1", "2", "100"}, Flex: false},
		{Header: "NAME", Values: []string{"short", "very-long-name-that-exceeds", "mid"}, Flex: true},
		{Header: "STATUS", Values: []string{"filed", "implemented", "merged"}, Flex: false},
	}

	var buf bytes.Buffer
	render.RenderTable(cols, &buf, false)
	output := buf.String()

	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) != 4 {
		t.Errorf("expected 4 lines, got %d", len(lines))
	}

	header := lines[0]
	if !strings.Contains(header, "ID") || !strings.Contains(header, "NAME") || !strings.Contains(header, "STATUS") {
		t.Errorf("header: %s", header)
	}

	for _, line := range lines[1:] {
		if strings.Count(line, "│") != 2 {
			t.Errorf("row should have 3 columns: %s", line)
		}
	}
}

func TestTableNonTerminalWriterUncapped(t *testing.T) {
	longValue := strings.Repeat("x", 100)
	cols := []render.TableColumn{
		{Header: "SHORT", Values: []string{"a", "b"}, Flex: false},
		{Header: "LONG", Values: []string{longValue, longValue}, Flex: true},
	}

	var buf bytes.Buffer
	render.RenderTable(cols, &buf, true)
	output := buf.String()

	if strings.Contains(output, "…") {
		t.Errorf("non-terminal writer should not be width-capped even with isTTY: %s", output)
	}
	if !strings.Contains(output, longValue) {
		t.Errorf("long value should be intact on a non-terminal writer: %s", output)
	}
}

func TestTablePipedOutputUncapped(t *testing.T) {
	longValue := strings.Repeat("x", 100)
	cols := []render.TableColumn{
		{Header: "SHORT", Values: []string{"a", "b"}, Flex: false},
		{Header: "LONG", Values: []string{longValue, longValue}, Flex: true},
	}

	var buf bytes.Buffer
	render.RenderTable(cols, &buf, false)
	output := buf.String()

	if strings.Contains(output, "…") {
		t.Errorf("piped output should not be truncated: %s", output)
	}
	if !strings.Contains(output, longValue) {
		t.Errorf("piped output should contain full long value")
	}
}

func TestTableMultibyteContent(t *testing.T) {
	cols := []render.TableColumn{
		{Header: "NAME", Values: []string{"测试", "hello", "🎉🎊"}, Flex: true},
		{Header: "STATUS", Values: []string{"filed", "implemented", "merged"}, Flex: false},
	}

	var buf bytes.Buffer
	render.RenderTable(cols, &buf, false)
	output := buf.String()

	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) != 4 {
		t.Errorf("expected 4 lines, got %d", len(lines))
	}

	for _, line := range lines[1:] {
		if strings.Count(line, "│") != 1 {
			t.Errorf("row should have 2 columns: %s", line)
		}
	}
}

func TestIsTerminalBuffer(t *testing.T) {
	if render.IsTerminal(&bytes.Buffer{}) {
		t.Error("bytes.Buffer should not be detected as a terminal")
	}
}
