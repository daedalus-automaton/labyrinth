package labyrinth

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type TableColumn struct {
	Header string
	Values []string
	Flex   bool
}

func runeLen(s string) int {
	return len([]rune(s))
}

func runeTruncate(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes > 1 {
		return string(runes[:maxRunes-1]) + "…"
	}
	return string(runes[:maxRunes])
}

func padRightRunes(s string, width int) string {
	runes := []rune(s)
	if len(runes) >= width {
		return s
	}
	return s + strings.Repeat(" ", width-len(runes))
}

func padRight(s string, width int) string {
	if len(s) >= width {
		return s
	}
	return s + strings.Repeat(" ", width-len(s))
}

func RenderTable(columns []TableColumn, out io.Writer, isTTY bool) {
	if len(columns) == 0 {
		return
	}
	numRows := len(columns[0].Values)
	widths := make([]int, len(columns))
	for i, col := range columns {
		widths[i] = runeLen(col.Header)
		for _, v := range col.Values {
			if l := runeLen(v); l > widths[i] {
				widths[i] = l
			}
		}
	}
	if isTTY {
		termWidth := getTermWidth(out)
		if termWidth > 0 {
			totalWidth := 0
			for _, w := range widths {
				totalWidth += w + 3
			}
			totalWidth -= 3
			if totalWidth > termWidth {
				flexIdx := -1
				maxFlexWidth := 0
				for i, col := range columns {
					if col.Flex && widths[i] > maxFlexWidth {
						maxFlexWidth = widths[i]
						flexIdx = i
					}
				}
				if flexIdx >= 0 {
					excess := totalWidth - termWidth
					if excess > 0 {
						newWidth := widths[flexIdx] - excess - 1
						if newWidth < 10 {
							newWidth = 10
						}
						widths[flexIdx] = newWidth
					}
				}
			}
		}
	}
	sep := " │ "
	headerParts := make([]string, len(columns))
	for i, col := range columns {
		headerParts[i] = padRightRunes(col.Header, widths[i])
	}
	fmt.Fprintln(out, strings.Join(headerParts, sep))
	for r := 0; r < numRows; r++ {
		rowParts := make([]string, len(columns))
		for i, col := range columns {
			val := col.Values[r]
			val = runeTruncate(val, widths[i])
			rowParts[i] = padRightRunes(val, widths[i])
		}
		fmt.Fprintln(out, strings.Join(rowParts, sep))
	}
}

func termWidth(fd uintptr) int {
	var ws struct {
		Row    uint16
		Col    uint16
		XPixel uint16
		YPixel uint16
	}
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(syscall.TIOCGWINSZ), uintptr(unsafe.Pointer(&ws)))
	if errno == 0 && ws.Col > 0 {
		return int(ws.Col)
	}
	return 0
}

func getTermWidth(out io.Writer) int {
	f, ok := out.(*os.File)
	if !ok {
		return 0
	}
	return termWidth(f.Fd())
}

func FormatTime(ts int64) string {
	return time.Unix(ts, 0).Local().Format("2006-01-02 15:04")
}

func singleLine(s string) string {
	return strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(s)
}

func RenderListTable(tasks []*Task, out io.Writer, isTTY bool) {
	cols := []TableColumn{
		{Header: "ID", Flex: false},
		{Header: "STATUS", Flex: false},
		{Header: "GROUP", Flex: true},
		{Header: "SLUG", Flex: true},
		{Header: "CHANGED", Flex: false},
	}
	for i := range cols {
		cols[i].Values = make([]string, len(tasks))
	}
	for i, t := range tasks {
		cols[0].Values[i] = fmt.Sprintf("%d", t.ID)
		cols[1].Values[i] = t.Status
		cols[2].Values[i] = singleLine(t.GroupPath)
		cols[3].Values[i] = t.Slug
		cols[4].Values[i] = FormatTime(t.ChangedStatusAt)
	}
	RenderTable(cols, out, isTTY)
}

func RenderProjectsTable(projects []Project, counts map[string][2]int, out io.Writer, isTTY bool) {
	cols := []TableColumn{
		{Header: "PROJECT", Flex: true},
		{Header: "OPEN", Flex: false},
		{Header: "CLOSED", Flex: false},
	}
	for i := range cols {
		cols[i].Values = make([]string, len(projects))
	}
	for i, p := range projects {
		cols[0].Values[i] = p.Name
		c := counts[p.Name]
		cols[1].Values[i] = fmt.Sprintf("%d", c[0])
		cols[2].Values[i] = fmt.Sprintf("%d", c[1])
	}
	RenderTable(cols, out, isTTY)
}

func RenderShow(task *Task, out io.Writer) {
	fields := []struct {
		key   string
		value string
	}{
		{"id", fmt.Sprintf("%d", task.ID)},
		{"uuid", task.UUID},
		{"project", task.Project},
		{"slug", task.Slug},
		{"title", task.Title},
		{"brief", task.Brief},
		{"full_desc", task.FullDesc},
		{"status", task.Status},
		{"branch", task.Branch},
		{"date_filed", FormatTime(task.DateFiled)},
		{"changed_status_at", FormatTime(task.ChangedStatusAt)},
		{"group_path", task.GroupPath},
	}
	maxKey := 0
	for _, f := range fields {
		if len(f.key) > maxKey {
			maxKey = len(f.key)
		}
	}
	for _, f := range fields {
		fmt.Fprintf(out, "%s: %s\n", padRight(f.key, maxKey), f.value)
	}
}

func RenderBranches(branches []RefInfo, taskMap map[string]*Task, out io.Writer, isTTY bool) {
	cols := []TableColumn{
		{Header: "BRANCH", Flex: true},
		{Header: "TASK", Flex: true},
		{Header: "STATUS", Flex: false},
	}
	for i := range cols {
		cols[i].Values = make([]string, len(branches))
	}
	for i, b := range branches {
		cols[0].Values[i] = b.Name
		if t, ok := taskMap[b.Name]; ok {
			cols[1].Values[i] = t.Slug
			cols[2].Values[i] = t.Status
		} else {
			cols[1].Values[i] = ""
			cols[2].Values[i] = ""
		}
	}
	RenderTable(cols, out, isTTY)
}

func RenderGrade(results []GradeResult, out io.Writer, isTTY bool) {
	cols := []TableColumn{
		{Header: "TASK", Flex: true},
		{Header: "BRANCH", Flex: true},
		{Header: "STATUS", Flex: false},
		{Header: "MESSAGE", Flex: true},
	}
	for i := range cols {
		cols[i].Values = make([]string, len(results))
	}
	for i, r := range results {
		cols[0].Values[i] = r.TaskSlug
		cols[1].Values[i] = r.Branch
		if r.Merged {
			cols[2].Values[i] = "merged"
		} else {
			cols[2].Values[i] = "not-merged"
		}
		cols[3].Values[i] = r.Message
	}
	RenderTable(cols, out, isTTY)
}

type JSONTask struct {
	ID              int64  `json:"id"`
	UUID            string `json:"uuid"`
	Project         string `json:"project"`
	Slug            string `json:"slug"`
	Title           string `json:"title"`
	Brief           string `json:"brief"`
	FullDesc        string `json:"full_desc"`
	Status          string `json:"status"`
	Branch          string `json:"branch"`
	DateFiled       int64  `json:"date_filed"`
	ChangedStatusAt int64  `json:"changed_status_at"`
	GroupPath       string `json:"group_path"`
}

func ToJSONList(tasks []*Task) ([]byte, error) {
	jtasks := make([]JSONTask, 0, len(tasks))
	for _, t := range tasks {
		jtasks = append(jtasks, JSONTask{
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
			GroupPath:       t.GroupPath,
		})
	}
	return json.MarshalIndent(jtasks, "", "  ")
}

func ToJSONProjects(projects []Project, counts map[string][2]int) ([]byte, error) {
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

func ToJSONShow(task *Task) ([]byte, error) {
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
		DateFiled:       task.DateFiled,
		ChangedStatusAt: task.ChangedStatusAt,
		GroupPath:       task.GroupPath,
	}, "", "  ")
}

func ToJSONGrade(results []GradeResult) ([]byte, error) {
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
