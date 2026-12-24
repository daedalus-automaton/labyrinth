package render

import (
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/daedalus-garage/labyrinth/internal/git"
	"github.com/daedalus-garage/labyrinth/internal/grade"
	"github.com/daedalus-garage/labyrinth/internal/store"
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

func IsTerminal(w io.Writer) bool {
	return getTermWidth(w) > 0
}

func FormatTime(ts int64) string {
	return time.Unix(ts, 0).Local().Format("2006-01-02 15:04")
}

func singleLine(s string) string {
	return strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(s)
}

func RenderListTable(tasks []*store.Task, out io.Writer, isTTY bool, showBranch bool) {
	cols := []TableColumn{
		{Header: "ID", Flex: false},
		{Header: "STATUS", Flex: false},
		{Header: "EFFORT", Flex: true},
		{Header: "PRIORITY", Flex: false},
		{Header: "SLUG", Flex: true},
		{Header: "CHANGED", Flex: false},
	}
	if showBranch {
		cols = append(cols,
			TableColumn{Header: "BRANCH", Flex: true},
			TableColumn{Header: "COMMIT", Flex: false},
		)
	}
	for i := range cols {
		cols[i].Values = make([]string, len(tasks))
	}
	for i, t := range tasks {
		cols[0].Values[i] = fmt.Sprintf("%d", t.ID)
		cols[1].Values[i] = t.Status
		cols[2].Values[i] = singleLine(t.EffectiveEffort())
		cols[3].Values[i] = singleLine(t.EffectivePriority())
		cols[4].Values[i] = t.Slug
		cols[5].Values[i] = FormatTime(t.ChangedStatusAt)
		if showBranch {
			cols[6].Values[i] = orDash(t.Branch)
			cols[7].Values[i] = orDash(shortHash(t.CommitHash))
		}
	}
	RenderTable(cols, out, isTTY)
}

// shortHash renders a commit hash in the 7-char short form; orDash maps the
// empty string to "-" so unset cells stay visible in the table.
func shortHash(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}
	return hash
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func RenderProjectsTable(projects []store.Project, counts map[string][2]int, out io.Writer, isTTY bool) {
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

func RenderShow(task *store.Task, out io.Writer) {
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
		{"commit_hash", task.CommitHash},
		{"date_filed", FormatTime(task.DateFiled)},
		{"changed_status_at", FormatTime(task.ChangedStatusAt)},
		{"effort", task.EffectiveEffort()},
		{"priority", task.EffectivePriority()},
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

func RenderBranches(branches []git.RefInfo, taskMap map[string]*store.Task, out io.Writer, isTTY bool) {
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

func RenderGrade(results []grade.GradeResult, out io.Writer, isTTY bool) {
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
