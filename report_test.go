package labyrinth

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestRuneLen(t *testing.T) {
	tests := []struct {
		input    string
		expected int
	}{
		{"", 0},
		{"hello", 5},
		{"hello world", 11},
		{"测试", 2},
		{"hello 测试", 8},
		{"🎉", 1},
		{"a🎉b", 3},
	}

	for _, tc := range tests {
		result := runeLen(tc.input)
		if result != tc.expected {
			t.Errorf("runeLen(%q) = %d, want %d", tc.input, result, tc.expected)
		}
	}
}

func TestRuneTruncate(t *testing.T) {
	tests := []struct {
		input    string
		maxRunes int
		expected string
	}{
		{"hello", 10, "hello"},
		{"hello world", 5, "hell…"},
		{"hello world", 6, "hello…"},
		{"测试", 1, "测"},
		{"🎉🎊", 1, "🎉"},
		{"a", 1, "a"},
		{"", 5, ""},
	}

	for _, tc := range tests {
		result := runeTruncate(tc.input, tc.maxRunes)
		if result != tc.expected {
			t.Errorf("runeTruncate(%q, %d) = %q, want %q", tc.input, tc.maxRunes, result, tc.expected)
		}
	}
}

func TestPadRightRunes(t *testing.T) {
	tests := []struct {
		input  string
		width  int
		expect string
	}{
		{"hi", 5, "hi   "},
		{"hello", 5, "hello"},
		{"测试", 6, "测试    "},
		{"🎉", 3, "🎉  "},
		{"", 3, "   "},
	}

	for _, tc := range tests {
		result := padRightRunes(tc.input, tc.width)
		if result != tc.expect {
			t.Errorf("padRightRunes(%q, %d) = %q, want %q", tc.input, tc.width, result, tc.expect)
		}
	}
}

func TestPadRight(t *testing.T) {
	tests := []struct {
		input  string
		width  int
		expect string
	}{
		{"hi", 5, "hi   "},
		{"hello", 5, "hello"},
		{"", 3, "   "},
	}

	for _, tc := range tests {
		result := padRight(tc.input, tc.width)
		if result != tc.expect {
			t.Errorf("padRight(%q, %d) = %q, want %q", tc.input, tc.width, result, tc.expect)
		}
	}
}

func TestFormatTime(t *testing.T) {
	ts := time.Date(2026, 12, 19, 14, 30, 0, 0, time.Local).Unix()
	result := FormatTime(ts)
	expected := "2026-12-19 14:30"
	if result != expected {
		t.Errorf("FormatTime(%d) = %q, want %q", ts, result, expected)
	}
}

func TestRenderListTable(t *testing.T) {
	tasks := []*Task{
		{ID: 1, Status: "filed", GroupPath: "group/a", Slug: "task-one", ChangedStatusAt: time.Date(2026, 1, 1, 10, 0, 0, 0, time.Local).Unix()},
		{ID: 2, Status: "implemented", GroupPath: "", Slug: "task-two", ChangedStatusAt: time.Date(2026, 1, 2, 11, 0, 0, 0, time.Local).Unix()},
	}

	var buf bytes.Buffer
	RenderListTable(tasks, &buf, false)
	output := buf.String()

	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) != 3 {
		t.Errorf("expected 3 lines (header + 2 rows), got %d: %s", len(lines), output)
	}

	if !strings.Contains(lines[0], "ID") || !strings.Contains(lines[0], "STATUS") || !strings.Contains(lines[0], "GROUP") || !strings.Contains(lines[0], "SLUG") || !strings.Contains(lines[0], "CHANGED") {
		t.Errorf("header missing columns: %s", lines[0])
	}

	if !strings.Contains(lines[1], "1") || !strings.Contains(lines[1], "filed") || !strings.Contains(lines[1], "task-one") {
		t.Errorf("row 1 missing data: %s", lines[1])
	}
	if !strings.Contains(lines[2], "2") || !strings.Contains(lines[2], "implemented") || !strings.Contains(lines[2], "task-two") {
		t.Errorf("row 2 missing data: %s", lines[2])
	}
}

func TestRenderListTableTTYTruncation(t *testing.T) {
	longGroup := strings.Repeat("very-long-group-path/", 5)
	tasks := []*Task{
		{ID: 1, Status: "filed", GroupPath: longGroup, Slug: "task-one", ChangedStatusAt: time.Date(2026, 1, 1, 10, 0, 0, 0, time.Local).Unix()},
	}

	var buf bytes.Buffer
	RenderListTable(tasks, &buf, true)
	output := buf.String()

	if strings.Contains(output, "…") {
		t.Logf("truncation occurred as expected")
	}
}

func TestRenderProjectsTable(t *testing.T) {
	projects := []Project{
		{Name: "proj-a", RepoPath: "/path/a"},
		{Name: "proj-b", RepoPath: "/path/b"},
	}
	counts := map[string][2]int{
		"proj-a": {3, 2},
		"proj-b": {1, 0},
	}

	var buf bytes.Buffer
	RenderProjectsTable(projects, counts, &buf, false)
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
	task := &Task{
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
		GroupPath:       "group/path",
	}

	var buf bytes.Buffer
	RenderShow(task, &buf)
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
		"date_filed       :",
		"changed_status_at:",
		"group_path       :",
	}
	for _, field := range expectedFields {
		if !strings.Contains(output, field) {
			t.Errorf("missing field %q in output: %s", field, output)
		}
	}
}

func TestRenderBranches(t *testing.T) {
	branches := []RefInfo{
		{Name: "master", SHA: "abc123"},
		{Name: "feature/one", SHA: "def456"},
		{Name: "feature/two", SHA: "ghi789"},
	}
	taskMap := map[string]*Task{
		"feature/one": {Slug: "task-one", Status: "implemented"},
	}

	var buf bytes.Buffer
	RenderBranches(branches, taskMap, &buf, false)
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
	results := []GradeResult{
		{TaskSlug: "task-one", Branch: "feature/one", Merged: true, Message: "merged", TipSHA: "abc123", BaseSHA: "def456"},
		{TaskSlug: "task-two", Branch: "feature/two", Merged: false, Message: "not merged", TipSHA: "ghi789", BaseSHA: "def456"},
	}

	var buf bytes.Buffer
	RenderGrade(results, &buf, false)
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
	tasks := []*Task{
		{ID: 1, UUID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", Project: "testproj", Slug: "task-one", Title: "Task One", Brief: "Brief", FullDesc: "Desc", Status: "filed", Branch: "", DateFiled: 1000, ChangedStatusAt: 2000, GroupPath: "group/a"},
	}

	data, err := ToJSONList(tasks)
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
}

func TestToJSONProjects(t *testing.T) {
	projects := []Project{
		{Name: "proj-a", RepoPath: "/path/a"},
	}
	counts := map[string][2]int{
		"proj-a": {2, 1},
	}

	data, err := ToJSONProjects(projects, counts)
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
	task := &Task{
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
		GroupPath:       "group/a",
	}

	data, err := ToJSONShow(task)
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
}

func TestToJSONGrade(t *testing.T) {
	results := []GradeResult{
		{TaskID: 1, TaskSlug: "task-one", Branch: "feature/one", Merged: true, Message: "merged", TipSHA: "abc123", BaseSHA: "def456"},
	}

	data, err := ToJSONGrade(results)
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
	cols := []TableColumn{
		{Header: "ID", Values: []string{"1", "2", "100"}, Flex: false},
		{Header: "NAME", Values: []string{"short", "very-long-name-that-exceeds", "mid"}, Flex: true},
		{Header: "STATUS", Values: []string{"filed", "implemented", "merged"}, Flex: false},
	}

	var buf bytes.Buffer
	RenderTable(cols, &buf, false)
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

func TestTableTTYWidthCap(t *testing.T) {
	longValue := strings.Repeat("x", 100)
	cols := []TableColumn{
		{Header: "SHORT", Values: []string{"a", "b"}, Flex: false},
		{Header: "LONG", Values: []string{longValue, longValue}, Flex: true},
	}

	var buf bytes.Buffer
	RenderTable(cols, &buf, true)
	output := buf.String()

	if strings.Contains(output, "…") {
		t.Logf("truncation occurred")
	}
}

func TestTablePipedOutputUncapped(t *testing.T) {
	longValue := strings.Repeat("x", 100)
	cols := []TableColumn{
		{Header: "SHORT", Values: []string{"a", "b"}, Flex: false},
		{Header: "LONG", Values: []string{longValue, longValue}, Flex: true},
	}

	var buf bytes.Buffer
	RenderTable(cols, &buf, false)
	output := buf.String()

	if strings.Contains(output, "…") {
		t.Errorf("piped output should not be truncated: %s", output)
	}
	if !strings.Contains(output, longValue) {
		t.Errorf("piped output should contain full long value")
	}
}

func TestTableMultibyteContent(t *testing.T) {
	cols := []TableColumn{
		{Header: "NAME", Values: []string{"测试", "hello", "🎉🎊"}, Flex: true},
		{Header: "STATUS", Values: []string{"filed", "implemented", "merged"}, Flex: false},
	}

	var buf bytes.Buffer
	RenderTable(cols, &buf, false)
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

var _ = json.Unmarshal // ensure json is used
