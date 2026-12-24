package cli_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"database/sql"

	"runtime/debug"

	_ "modernc.org/sqlite"

	"github.com/daedalus-garage/labyrinth/internal/cli"
	"github.com/daedalus-garage/labyrinth/internal/git"
	lstore "github.com/daedalus-garage/labyrinth/internal/store"
)

func newTestCLI(t *testing.T) (*lstore.Store, string, string, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	repoPath := filepath.Join(tmpDir, "repo")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}

	err = initGitRepoForCLI(repoPath)
	if err != nil {
		t.Fatalf("initGitRepo: %v", err)
	}

	t.Chdir(repoPath)

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}

	return store, dbPath, repoPath, stdout, stderr
}

func initGitRepoForCLI(repoPath string) error {
	if err := os.MkdirAll(repoPath, 0o755); err != nil {
		return err
	}
	ctx := context.Background()

	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@example.com"},
		{"git", "config", "user.name", "Test User"},
		{"git", "commit", "--allow-empty", "-m", "Initial commit"},
	}

	for _, args := range cmds {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = repoPath
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("%s: %w: %s", strings.Join(args, " "), err, string(out))
		}
	}
	return nil
}

func runCLI(t *testing.T, dbPath string, args ...string) (string, string, int) {
	t.Helper()
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exitCode := cli.Run(cli.RunOptions{
		DBPath: dbPath,
		Args:   args,
		Stdout: stdout,
		Stderr: stderr,
	})
	return stdout.String(), stderr.String(), exitCode
}

func TestCLIHelp(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	stdout, stderr, code := runCLI(t, dbPath, "--help")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0", code)
	}
	if !strings.Contains(stdout, "usage: labyrinth [-v | --version] [-h | --help]") {
		t.Errorf("help missing version/help banner line: %s", stdout)
	}
	if !strings.Contains(stdout, "labyrinth new") {
		t.Errorf("help missing 'new' command: %s", stdout)
	}
	if !strings.Contains(stdout, "labyrinth list") {
		t.Errorf("help missing 'list' command: %s", stdout)
	}
	if !strings.Contains(stdout, "labyrinth show <task> [--json] [-p <project>]") {
		t.Errorf("help missing show line with -p/--project: %s", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr should be empty for --help: %s", stderr)
	}
}

func TestREADMEUsageMatchesHelp(t *testing.T) {
	data, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}
	block, ok := readmeUsageCommands(string(data))
	if !ok {
		t.Fatal("no command rows found under '## Usage' in README.md")
	}

	var buf bytes.Buffer
	code := cli.Run(cli.RunOptions{
		ConfigDir: "",
		DBPath:    "",
		Args:      []string{"--help"},
		Stdout:    &buf,
		Stderr:    &bytes.Buffer{},
	})
	if code != 0 {
		t.Fatalf("cli.Run --help: exit code %d, want 0", code)
	}
	usage, ok := usageLinesFromHelp(buf.String())
	if !ok {
		t.Fatalf("help output missing 'run' footer line: %q", buf.String())
	}

	want := strings.Join(usage, "\n")
	if block != want {
		t.Errorf("README '## Usage' block does not match help output\n--- README ---\n%s\n--- help ---\n%s", block, want)
	}
}

// readmeUsageCommands extracts the Command-column synopses of the usage table
// under '## Usage' and returns them joined by newline, unescaping the '\|'
// table escapes back to pipes so the result stays byte-comparable with the
// usage lines of the help output.
func readmeUsageCommands(readme string) (string, bool) {
	var underHeading bool
	var block []string
	for _, line := range strings.Split(readme, "\n") {
		if line == "## Usage" {
			underHeading = true
			continue
		}
		if !underHeading || !strings.HasPrefix(line, "| `labyrinth") {
			continue
		}
		open := strings.Index(line, "`")
		end := strings.Index(line[open+1:], "`")
		if end < 0 {
			continue
		}
		cell := line[open+1 : open+1+end]
		block = append(block, strings.ReplaceAll(cell, `\|`, "|"))
	}
	if len(block) == 0 {
		return "", false
	}
	return strings.Join(block, "\n"), true
}

func usageLinesFromHelp(out string) ([]string, bool) {
	var lines []string
	for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		line = strings.TrimPrefix(strings.TrimLeft(line, " "), "usage: ")
		if line == "" {
			continue
		}
		if line == "run 'labyrinth help' for this message" {
			return lines, true
		}
		lines = append(lines, line)
	}
	return nil, false
}

func TestCLIHelpShort(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	stdout, stderr, code := runCLI(t, dbPath, "-h")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0", code)
	}
	if !strings.Contains(stdout, "labyrinth new") {
		t.Errorf("help missing 'new' command: %s", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr should be empty for -h: %s", stderr)
	}
}

func TestCLIHelpSubcommand(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	stdout, stderr, code := runCLI(t, dbPath, "help")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0", code)
	}
	if !strings.Contains(stdout, "labyrinth new") {
		t.Errorf("help missing 'new' command: %s", stdout)
	}
	if !strings.Contains(stdout, "labyrinth list") {
		t.Errorf("help missing 'list' command: %s", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr should be empty for help subcommand: %s", stderr)
	}
}

// Every subcommand that owns a usage block answers --help with it: exit 0,
// the synopsis on stdout, nothing on stderr. help and version keep their
// existing faces (pinned below) and the hidden __complete probe has no help
// face by design, so neither appears here.
func TestCLISubcommandHelp(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	cases := []struct {
		subcmd string
		want   []string
	}{
		{"init", []string{"usage: labyrinth init"}},
		{"new", []string{"usage: labyrinth new <title> --brief <text> --desc <text> [-p <project>] [--effort <level>] [--priority <level>]"}},
		{"list", []string{"usage: labyrinth list [-s <state>] [-S <column>] [--desc] [-b | --branches] [-a | --all] [-h | --hide <status>...] [--json] [-p <project>]"}},
		{"projects", []string{"usage: labyrinth projects [--json]"}},
		{"show", []string{"usage: labyrinth show <task> [--json] [-p <project>]"}},
		{"set", []string{"usage: labyrinth set <task> [--title <t>] [--brief <b>] [--effort <level>] [--priority <level>] [-p <project>]"}},
		{"edit", []string{"usage: labyrinth edit <task> [-p <project>]"}},
		{"state", []string{"usage: labyrinth state <task> <filed|started|implemented|merged|indexed|deleted|deferred|failed|undefined> [-p <project>]"}},
		{"attach", []string{"usage: labyrinth attach <task> <branch-ref> [--commit <hash>] [-p <project>]"}},
		{"defer", []string{"usage: labyrinth defer <task> [-p <project>]"}},
		{"delete", []string{"usage: labyrinth delete <task> [-p <project>]"}},
		{"index", []string{"usage: labyrinth index <task> [-p <project>]"}},
		{"prune", []string{"usage: labyrinth prune [<task>...] [-p <project>]"}},
		{"branches", []string{"usage: labyrinth branches [-p <project>]"}},
		{"grade", []string{"usage: labyrinth grade [task...] [-d | --default | -b | --branch <ref>] [--json] [-p <project>]"}},
		{"completions", []string{
			"usage: labyrinth completions <bash|zsh|fish>",
			"labyrinth completions install [bash|zsh|fish]",
		}},
	}

	for _, tc := range cases {
		t.Run(tc.subcmd, func(t *testing.T) {
			stdout, stderr, code := runCLI(t, dbPath, tc.subcmd, "--help")
			if code != 0 {
				t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
			}
			if stderr != "" {
				t.Errorf("stderr should be empty for %s --help: %s", tc.subcmd, stderr)
			}
			for _, line := range tc.want {
				if !strings.Contains(stdout, line) {
					t.Errorf("%s --help missing synopsis line %q: %s", tc.subcmd, line, stdout)
				}
			}
		})
	}
}

// The flag list renders from the same short/long/usage copy as the parser's
// flagDefs. list documents -h as --hide (below the top level only the long
// --help form is help), new documents its flags, and flagless commands print
// no flags section at all.
func TestCLISubcommandHelpRendersFlags(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	stdout, _, code := runCLI(t, dbPath, "list", "--help")
	if code != 0 {
		t.Fatalf("list --help exit code: got %d, want 0", code)
	}
	for _, want := range []string{
		"-p, --project <project>",
		"-s, --state <state>",
		"-S, --sort <column>",
		"--desc",
		"-b, --branches",
		"-a, --all",
		"-h, --hide <status>",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("list --help missing flag line %q: %s", want, stdout)
		}
	}

	stdout, _, code = runCLI(t, dbPath, "new", "--help")
	if code != 0 {
		t.Fatalf("new --help exit code: got %d, want 0", code)
	}
	for _, want := range []string{
		"--brief <text>",
		"--desc <text>",
		"-p, --project <project>",
		"-e, --effort <level>",
		"--priority <level>",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("new --help missing flag line %q: %s", want, stdout)
		}
	}

	stdout, _, code = runCLI(t, dbPath, "init", "--help")
	if code != 0 {
		t.Fatalf("init --help exit code: got %d, want 0", code)
	}
	if strings.Contains(stdout, "flags:") {
		t.Errorf("flagless command should print no flags section: %s", stdout)
	}
}

// help keeps answering with the full block even when --help rides along, and
// version keeps its no-usage face: --help below the top level never invents
// a usage block for either.
func TestCLISubcommandHelpTopLevelFacesUnchanged(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	stdout, stderr, code := runCLI(t, dbPath, "help", "--help")
	if code != 0 {
		t.Errorf("help --help exit code: got %d, want 0", code)
	}
	if !strings.Contains(stdout, "usage: labyrinth [-v | --version] [-h | --help]") {
		t.Errorf("help --help should print the full block: %s", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr should be empty for help --help: %s", stderr)
	}

	stdout, _, code = runCLI(t, dbPath, "version", "--help")
	if code != 0 {
		t.Errorf("version --help exit code: got %d, want 0", code)
	}
	if strings.TrimSpace(stdout) == "" {
		t.Errorf("version --help should print the version: %s", stdout)
	}
	if strings.Contains(stdout, "usage:") {
		t.Errorf("version has no usage face and must not grow one: %s", stdout)
	}
}

// Help short-circuits before any flag or argument validation: new --help
// prints its usage instead of complaining about the missing --brief/--desc.
func TestCLISubcommandHelpSkipsValidation(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	stdout, stderr, code := runCLI(t, dbPath, "new", "--help")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0", code)
	}
	if !strings.Contains(stdout, "usage: labyrinth new <title>") {
		t.Errorf("new --help should print new's usage: %s", stdout)
	}
	if strings.Contains(stderr, "--brief is required") || strings.Contains(stderr, "--desc is required") {
		t.Errorf("help must not run required-flag validation: %s", stderr)
	}
	if stderr != "" {
		t.Errorf("stderr should be empty for new --help: %s", stderr)
	}
}

// The help face answers before any config or store work: it works even when
// the database path does not exist.
func TestCLISubcommandHelpNeedsNoStore(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "missing-dir", "test.db")

	stdout, stderr, code := runCLI(t, dbPath, "list", "--help")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "usage: labyrinth list") {
		t.Errorf("list --help should print list's usage: %s", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr should be empty for list --help: %s", stderr)
	}
}

// The -h collision stays settled: on list, -h is the value-taking --hide flag
// (never help), and commands without a registered -h keep unregistered-flag
// behavior — the long --help form is the only help below the top level.
func TestCLIListShortHStaysHide(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	_, stderr, code := runCLI(t, dbPath, "list", "-h")
	if code != 1 {
		t.Errorf("list -h exit code: got %d, want 1", code)
	}
	if !strings.Contains(stderr, "flag -h requires a value") {
		t.Errorf("-h should still be the value-taking hide flag: %s", stderr)
	}
	if !strings.Contains(stderr, "usage: labyrinth list") {
		t.Errorf("parse errors should show the subcommand usage: %s", stderr)
	}

	_, stderr, code = runCLI(t, dbPath, "projects", "-h")
	if code != 1 {
		t.Errorf("projects -h exit code: got %d, want 1", code)
	}
	if !strings.Contains(stderr, "unknown flag: -h") {
		t.Errorf("commands without -h keep unregistered-flag behavior: %s", stderr)
	}
	if !strings.Contains(stderr, "usage: labyrinth projects") {
		t.Errorf("parse errors should show the subcommand usage: %s", stderr)
	}
}

// A flag parse failure on a known subcommand prints the error line first and
// that subcommand's usage block after it, rendered from the same flag table
// as the help face, so help text and error text cannot drift apart.
func TestCLIErrorPathPrintsSubUsage(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	_, stderr, code := runCLI(t, dbPath, "list", "--bogus")
	if code != 1 {
		t.Errorf("exit code: got %d, want 1", code)
	}
	idxErr := strings.Index(stderr, "unknown flag: --bogus")
	idxUsage := strings.Index(stderr, "usage: labyrinth list")
	if idxErr < 0 || idxUsage < 0 {
		t.Fatalf("stderr should carry the error and list's usage: %s", stderr)
	}
	if idxErr > idxUsage {
		t.Errorf("error line should come before the usage block: %s", stderr)
	}
	if !strings.Contains(stderr, "flags:") || !strings.Contains(stderr, "-s, --state <state>") {
		t.Errorf("error path should render list's flag table: %s", stderr)
	}
}

// An unknown top-level command keeps today's face: error line plus the full
// top-level block, since no subcommand usage applies there.
func TestCLIUnknownCommandKeepsFullUsage(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	_, stderr, code := runCLI(t, dbPath, "bogus")
	if code != 1 {
		t.Errorf("exit code: got %d, want 1", code)
	}
	if !strings.Contains(stderr, "unknown command: bogus") {
		t.Errorf("stderr should name the unknown command: %s", stderr)
	}
	if !strings.Contains(stderr, "usage: labyrinth [-v | --version] [-h | --help]") {
		t.Errorf("unknown command should print the full top-level block: %s", stderr)
	}
}

func TestCLIVersion(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	stdout, stderr, code := runCLI(t, dbPath, "-v")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0", code)
	}
	if strings.TrimSpace(stdout) == "" {
		t.Errorf("version output: %s", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr should be empty: %s", stderr)
	}
}

func TestCLIVersionSubcommand(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	stdout, _, code := runCLI(t, dbPath, "version")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0", code)
	}
	if strings.TrimSpace(stdout) == "" {
		t.Errorf("version output: %s", stdout)
	}
}

func TestVersionFallbackDerivesFromBuildInfo(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	stdout, _, code := runCLI(t, dbPath, "version")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0", code)
	}

	var rev string
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" {
				rev = s.Value
			}
		}
	}

	short := rev
	if len(short) > 12 {
		short = short[:12]
	}

	switch {
	case short != "":
		// Test binaries built from a git checkout carry a vcs stamp; the
		// fallback must report it instead of the bare "(devel)" default.
		if !strings.HasPrefix(stdout, "devel-"+short) {
			t.Errorf("version output %q should start with devel-%s", stdout, short)
		}
	case strings.TrimSpace(stdout) != "(devel)":
		t.Errorf("no vcs stamp in build info, want bare default, got %q", stdout)
	}
}

func TestCLIInit(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	repoPath := filepath.Join(tmpDir, "repo")

	err := os.MkdirAll(repoPath, 0o755)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	ctx := context.Background()
	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@example.com"},
		{"git", "config", "user.name", "Test User"},
		{"git", "commit", "--allow-empty", "-m", "Initial commit"},
	}
	for _, args := range cmds {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = repoPath
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", strings.Join(args, " "), err, string(out))
		}
	}

	t.Chdir(repoPath)

	_, stderr, code := runCLI(t, dbPath, "init")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if stderr != "" {
		t.Errorf("stderr should be empty: %s", stderr)
	}

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	projects, err := store.ListProjects()
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(projects) != 1 {
		t.Errorf("expected 1 project, got %d", len(projects))
	}
	if projects[0].Name != "repo" {
		t.Errorf("project name: got %q, want %q", projects[0].Name, "repo")
	}
	if projects[0].RepoPath != repoPath {
		t.Errorf("repo_path: got %q, want %q", projects[0].RepoPath, repoPath)
	}
}

func TestCLIInitIdempotent(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	repoPath := filepath.Join(tmpDir, "repo")

	err := os.MkdirAll(repoPath, 0o755)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	ctx := context.Background()
	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@example.com"},
		{"git", "config", "user.name", "Test User"},
		{"git", "commit", "--allow-empty", "-m", "Initial commit"},
	}
	for _, args := range cmds {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = repoPath
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", strings.Join(args, " "), err, string(out))
		}
	}

	t.Chdir(repoPath)

	_, stderr, code := runCLI(t, dbPath, "init")
	if code != 0 {
		t.Errorf("first init: exit code %d, stderr: %s", code, stderr)
	}

	_, stderr, code = runCLI(t, dbPath, "init")
	if code != 0 {
		t.Errorf("second init: exit code %d, stderr: %s", code, stderr)
	}
}

func TestCLINew(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	_, stderr, code := runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief desc", "--desc", "Full desc")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	tasks, err := store.ListTasks("repo", "", "", false)
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	if len(tasks) != 1 {
		t.Errorf("expected 1 task, got %d", len(tasks))
	}
	if tasks[0].Title != "Test Task" {
		t.Errorf("title: %q", tasks[0].Title)
	}
	if tasks[0].Brief != "Brief desc" {
		t.Errorf("brief: %q", tasks[0].Brief)
	}
	if tasks[0].FullDesc != "Full desc" {
		t.Errorf("full_desc: %q", tasks[0].FullDesc)
	}
	if tasks[0].Status != "filed" {
		t.Errorf("status: %q", tasks[0].Status)
	}
	if tasks[0].Slug != "test-task" {
		t.Errorf("slug: %q", tasks[0].Slug)
	}
	if tasks[0].UUID == "" {
		t.Error("uuid should be generated")
	}
}

func TestCLINewMissingTitle(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	_, stderr, code := runCLI(t, dbPath, "new", "--brief", "Brief", "--desc", "Desc")
	if code != 1 {
		t.Errorf("exit code: got %d, want 1", code)
	}
	if !strings.Contains(stderr, "usage: labyrinth new <title>") {
		t.Errorf("stderr: %s", stderr)
	}
}

func TestCLINewMissingBrief(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	_, stderr, code := runCLI(t, dbPath, "new", "Title", "--desc", "Desc")
	if code != 1 {
		t.Errorf("exit code: got %d, want 1", code)
	}
	if !strings.Contains(stderr, "--brief is required") {
		t.Errorf("stderr: %s", stderr)
	}
}

func TestCLINewMissingDesc(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	_, stderr, code := runCLI(t, dbPath, "new", "Title", "--brief", "Brief")
	if code != 1 {
		t.Errorf("exit code: got %d, want 1", code)
	}
	if !strings.Contains(stderr, "--desc is required") {
		t.Errorf("stderr: %s", stderr)
	}
}

func TestCLINewDuplicateSlug(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	_, stderr, code := runCLI(t, dbPath, "new", "Test Task", "--brief", "B1", "--desc", "D1")
	if code != 0 {
		t.Fatalf("first new failed: %s", stderr)
	}

	_, stderr, code = runCLI(t, dbPath, "new", "Test Task", "--brief", "B2", "--desc", "D2")
	if code != 1 {
		t.Errorf("exit code: got %d, want 1", code)
	}
	if !strings.Contains(stderr, "duplicate slug") {
		t.Errorf("stderr: %s", stderr)
	}
}

func TestCLINewWithEffort(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	_, stderr, code := runCLI(t, dbPath, "new", "High Task", "--brief", "Brief", "--desc", "Desc", "--effort", "high")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	_, stderr, code = runCLI(t, dbPath, "new", "Short Task", "--brief", "Brief", "--desc", "Desc", "-e", "medium")
	if code != 0 {
		t.Errorf("exit code (-e): got %d, want 0, stderr: %s", code, stderr)
	}
	_, stderr, code = runCLI(t, dbPath, "new", "Default Task", "--brief", "Brief", "--desc", "Desc")
	if code != 0 {
		t.Errorf("exit code (default): got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	tasks, err := store.ListTasks("repo", "", "", false)
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	efforts := make(map[string]string, len(tasks))
	for _, task := range tasks {
		efforts[task.Slug] = task.Effort
	}
	if got := efforts["high-task"]; got != "high" {
		t.Errorf("--effort high: got %q, want %q", got, "high")
	}
	if got := efforts["short-task"]; got != "medium" {
		t.Errorf("-e medium: got %q, want %q", got, "medium")
	}
	if got := efforts["default-task"]; got != "" {
		t.Errorf("task created without --effort should store unset, got %q", got)
	}
}

func TestCLINewWithPriority(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	_, stderr, code := runCLI(t, dbPath, "new", "High Task", "--brief", "Brief", "--desc", "Desc", "--priority", "high")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	_, stderr, code = runCLI(t, dbPath, "new", "Custom Task", "--brief", "Brief", "--desc", "Desc", "--priority", "asap")
	if code != 0 {
		t.Errorf("exit code (custom): got %d, want 0, stderr: %s", code, stderr)
	}
	_, stderr, code = runCLI(t, dbPath, "new", "Default Task", "--brief", "Brief", "--desc", "Desc")
	if code != 0 {
		t.Errorf("exit code (default): got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	tasks, err := store.ListTasks("repo", "", "", false)
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	priorities := make(map[string]string, len(tasks))
	for _, task := range tasks {
		priorities[task.Slug] = task.Priority
	}
	if got := priorities["high-task"]; got != "high" {
		t.Errorf("--priority high: got %q, want %q", got, "high")
	}
	if got := priorities["custom-task"]; got != "asap" {
		t.Errorf("--priority asap (custom verbatim): got %q, want %q", got, "asap")
	}
	if got := priorities["default-task"]; got != "" {
		t.Errorf("task created without --priority should store unset, got %q", got)
	}
}

func TestCLIListEffortColumn(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Alpha Task", "--brief", "B1", "--desc", "D1", "--effort", "high")
	runCLI(t, dbPath, "new", "Beta Task", "--brief", "B2", "--desc", "D2")

	stdout, stderr, code := runCLI(t, dbPath, "list")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "EFFORT") {
		t.Errorf("missing EFFORT column header: %s", stdout)
	}

	rowFor := func(slug string) string {
		for _, line := range strings.Split(strings.TrimSpace(stdout), "\n") {
			if strings.Contains(line, slug) {
				return line
			}
		}
		return ""
	}
	alpha := rowFor("alpha-task")
	beta := rowFor("beta-task")
	if alpha == "" || beta == "" {
		t.Fatalf("missing list rows: %s", stdout)
	}
	if !strings.Contains(alpha, "high") {
		t.Errorf("alpha-task should show high effort: %s", alpha)
	}
	if !strings.Contains(beta, "low") {
		t.Errorf("unset effort should display as low: %s", beta)
	}
}

func TestCLIListPriorityColumn(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Alpha Task", "--brief", "B1", "--desc", "D1", "--priority", "high")
	runCLI(t, dbPath, "new", "Beta Task", "--brief", "B2", "--desc", "D2")

	stdout, stderr, code := runCLI(t, dbPath, "list")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "PRIORITY") {
		t.Errorf("missing PRIORITY column header: %s", stdout)
	}

	rowFor := func(slug string) string {
		for _, line := range strings.Split(strings.TrimSpace(stdout), "\n") {
			if strings.Contains(line, slug) {
				return line
			}
		}
		return ""
	}
	alpha := rowFor("alpha-task")
	beta := rowFor("beta-task")
	if alpha == "" || beta == "" {
		t.Fatalf("missing list rows: %s", stdout)
	}
	if !strings.Contains(alpha, "high") {
		t.Errorf("alpha-task should show high priority: %s", alpha)
	}
	if !strings.Contains(beta, "low") {
		t.Errorf("unset priority should display as low: %s", beta)
	}
}

// -S priority orders rows by stored text ascending (unset first, then
// "high" < "low" < "medium"); --desc inverts.
func TestCLIListSortPriority(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Medium Task", "--brief", "B", "--desc", "D", "--priority", "medium")
	runCLI(t, dbPath, "new", "Unset Task", "--brief", "B", "--desc", "D")
	runCLI(t, dbPath, "new", "High Task", "--brief", "B", "--desc", "D", "--priority", "high")

	slugsInOrder := func(stdout string) []string {
		var order []string
		for _, line := range strings.Split(strings.TrimSpace(stdout), "\n") {
			for _, slug := range []string{"medium-task", "unset-task", "high-task"} {
				if strings.Contains(line, slug) {
					order = append(order, slug)
				}
			}
		}
		return order
	}

	stdout, stderr, code := runCLI(t, dbPath, "list", "-S", "priority")
	if code != 0 {
		t.Fatalf("list -S priority exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	wantAsc := []string{"unset-task", "high-task", "medium-task"}
	if got := slugsInOrder(stdout); !slices.Equal(got, wantAsc) {
		t.Errorf("-S priority ascending (stored text): got %v, want %v", got, wantAsc)
	}

	stdout, stderr, code = runCLI(t, dbPath, "list", "-S", "priority", "--desc")
	if code != 0 {
		t.Fatalf("list -S priority --desc exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	wantDesc := []string{"medium-task", "high-task", "unset-task"}
	if got := slugsInOrder(stdout); !slices.Equal(got, wantDesc) {
		t.Errorf("-S priority --desc descending: got %v, want %v", got, wantDesc)
	}
}

// -S changed is the only renamed --sort mapping (changed -> changed_status_at);
// one spot check pins it end-to-end through the arg plumbing. The middle
// stamp separates the resulting order from any id-based ordering.
func TestCLIListSortChangedDesc(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Old Task", "--brief", "B", "--desc", "D")
	runCLI(t, dbPath, "new", "New Task", "--brief", "B", "--desc", "D")
	runCLI(t, dbPath, "new", "Mid Task", "--brief", "B", "--desc", "D")

	// new stamps every row inside the same second; give each a distinct
	// changed_status_at so the sort has something to discriminate.
	now := time.Now().Unix()
	stamps := map[string]int64{"old-task": now - 3, "new-task": now - 1, "mid-task": now - 2}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("setup db: %v", err)
	}
	for slug, at := range stamps {
		if _, err := db.Exec(`UPDATE tasks SET changed_status_at = ? WHERE slug = ?`, at, slug); err != nil {
			db.Close()
			t.Fatalf("stamp %s: %v", slug, err)
		}
	}
	db.Close()

	slugsInOrder := func(stdout string) []string {
		var order []string
		for _, line := range strings.Split(strings.TrimSpace(stdout), "\n") {
			for _, slug := range []string{"old-task", "new-task", "mid-task"} {
				if strings.Contains(line, slug) {
					order = append(order, slug)
				}
			}
		}
		return order
	}

	stdout, stderr, code := runCLI(t, dbPath, "list", "-S", "changed", "--desc")
	if code != 0 {
		t.Fatalf("list -S changed --desc exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	wantDesc := []string{"new-task", "mid-task", "old-task"}
	if got := slugsInOrder(stdout); !slices.Equal(got, wantDesc) {
		t.Errorf("-S changed --desc should list most recently changed first: got %v, want %v", got, wantDesc)
	}
}

// An unknown -S column is a usage error naming the valid columns.
func TestCLIListSortUnknownColumn(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Task One", "--brief", "B", "--desc", "D")

	_, stderr, code := runCLI(t, dbPath, "list", "-S", "bogus")
	if code != 1 {
		t.Fatalf("exit code: got %d, want 1", code)
	}
	if !strings.Contains(stderr, "unknown sort column: bogus") {
		t.Errorf("stderr should name the unknown column: %s", stderr)
	}
	for _, col := range []string{"id", "status", "effort", "priority", "slug", "changed"} {
		if !strings.Contains(stderr, col) {
			t.Errorf("stderr should name valid column %q: %s", col, stderr)
		}
	}
}

func TestCLINewAutoRegister(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	repoPath := filepath.Join(tmpDir, "repo")

	err := os.MkdirAll(repoPath, 0o755)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	ctx := context.Background()
	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@example.com"},
		{"git", "config", "user.name", "Test User"},
		{"git", "commit", "--allow-empty", "-m", "Initial commit"},
	}
	for _, args := range cmds {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = repoPath
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", strings.Join(args, " "), err, string(out))
		}
	}

	t.Chdir(repoPath)

	_, stderr, code := runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Desc")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer store.Close()

	projects, err := store.ListProjects()
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(projects) != 1 || projects[0].Name != "repo" {
		t.Errorf("project not auto-registered: %+v", projects)
	}
}

func TestCLINewProjectFlag(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	tmpDir2 := t.TempDir()
	repoPath2 := filepath.Join(tmpDir2, "repo2")

	err := os.MkdirAll(repoPath2, 0o755)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	ctx := context.Background()
	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@example.com"},
		{"git", "config", "user.name", "Test User"},
		{"git", "commit", "--allow-empty", "-m", "Initial commit"},
	}
	for _, args := range cmds {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = repoPath2
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", strings.Join(args, " "), err, string(out))
		}
	}

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	store.RegisterProject("repo2", repoPath2)
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Desc", "-p", "repo2")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, err := store.ListTasks("repo2", "", "", false)
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	if len(tasks) != 1 {
		t.Errorf("expected 1 task in repo2, got %d", len(tasks))
	}
	if tasks[0].Title != "Test Task" {
		t.Errorf("task title: %q", tasks[0].Title)
	}
	store.Close()
}

func TestCLIList(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Task One", "--brief", "B1", "--desc", "D1")
	runCLI(t, dbPath, "new", "Task Two", "--brief", "B2", "--desc", "D2")

	stdout, stderr, code := runCLI(t, dbPath, "list")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "task-one") {
		t.Errorf("missing task-one: %s", stdout)
	}
	if !strings.Contains(stdout, "task-two") {
		t.Errorf("missing task-two: %s", stdout)
	}
	if !strings.Contains(stdout, "ID") || !strings.Contains(stdout, "STATUS") || !strings.Contains(stdout, "SLUG") {
		t.Errorf("missing columns: %s", stdout)
	}
}

func TestCLIListStateFilter(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Task One", "--brief", "B1", "--desc", "D1")
	runCLI(t, dbPath, "new", "Task Two", "--brief", "B2", "--desc", "D2")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	var taskOneID int64
	for _, tsk := range tasks {
		if tsk.Slug == "task-one" {
			taskOneID = tsk.ID
			break
		}
	}
	store.UpdateTaskStatus(taskOneID, "implemented")
	store.Close()

	stdout, stderr, code := runCLI(t, dbPath, "list", "-s", "filed")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "task-two") {
		t.Errorf("missing task-two: %s", stdout)
	}
	if strings.Contains(stdout, "task-one") {
		t.Errorf("task-one should be filtered out: %s", stdout)
	}
}

func TestCLIListStateFilterStarted(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Task One", "--brief", "B1", "--desc", "D1")
	runCLI(t, dbPath, "new", "Task Two", "--brief", "B2", "--desc", "D2")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	var taskOneID int64
	for _, tsk := range tasks {
		if tsk.Slug == "task-one" {
			taskOneID = tsk.ID
			break
		}
	}
	store.UpdateTaskStatus(taskOneID, "started")
	store.Close()

	stdout, stderr, code := runCLI(t, dbPath, "list", "-s", "started")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "task-one") {
		t.Errorf("missing task-one: %s", stdout)
	}
	if strings.Contains(stdout, "task-two") {
		t.Errorf("task-two should be filtered out: %s", stdout)
	}
}

func TestCLIListStateFilterFailed(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Task One", "--brief", "B1", "--desc", "D1")
	runCLI(t, dbPath, "new", "Task Two", "--brief", "B2", "--desc", "D2")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	var taskOneID int64
	for _, tsk := range tasks {
		if tsk.Slug == "task-one" {
			taskOneID = tsk.ID
			break
		}
	}
	store.UpdateTaskStatus(taskOneID, "failed")
	store.Close()

	stdout, stderr, code := runCLI(t, dbPath, "list", "-s", "failed")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "task-one") {
		t.Errorf("missing task-one: %s", stdout)
	}
	if strings.Contains(stdout, "task-two") {
		t.Errorf("task-two should be filtered out: %s", stdout)
	}
}

func TestCLIListJSON(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Task One", "--brief", "B1", "--desc", "D1")

	stdout, stderr, code := runCLI(t, dbPath, "list", "--json")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	expectedFields := []string{"\"id\"", "\"uuid\"", "\"project\"", "\"slug\"", "\"title\"", "\"brief\"", "\"full_desc\"", "\"status\"", "\"branch\"", "\"date_filed\"", "\"changed_status_at\"", "\"effort\"", "\"priority\""}
	for _, field := range expectedFields {
		if !strings.Contains(stdout, field) {
			t.Errorf("missing JSON field %s: %s", field, stdout)
		}
	}
	if strings.Contains(stdout, "\"commit_hash\"") {
		t.Errorf("commit_hash is gated behind -b and must not appear in default list json: %s", stdout)
	}
	if !strings.Contains(stdout, "\"effort\": \"low\"") {
		t.Errorf("unset effort should be reported as low in list json: %s", stdout)
	}
	if !strings.Contains(stdout, "\"priority\": \"low\"") {
		t.Errorf("unset priority should be reported as low in list json: %s", stdout)
	}
	if strings.Contains(stdout, "group_path") {
		t.Errorf("group_path should not appear in json output: %s", stdout)
	}
}

func TestCLIListCommitColumns(t *testing.T) {
	_, dbPath, repoPath, _, _ := newTestCLI(t)

	ctx := context.Background()
	err := createBranchForCLI(ctx, repoPath, "feature/listed", "master")
	if err != nil {
		t.Fatalf("createBranch: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "feature/listed")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	hash, err := createCommitForCLI(ctx, repoPath, "Work", "feature.txt", "work")
	if err != nil {
		t.Fatalf("createCommit: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}

	runCLI(t, dbPath, "new", "Bound Task", "--brief", "B", "--desc", "D")
	runCLI(t, dbPath, "new", "Bare Task", "--brief", "B", "--desc", "D")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	boundID := tasks[0].ID
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "attach", strconv.FormatInt(boundID, 10), "feature/listed", "--commit", hash)
	if code != 0 {
		t.Fatalf("attach exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	// -b/--branches gates the BRANCH and COMMIT columns.
	stdout, stderr, code := runCLI(t, dbPath, "list", "-b")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "BRANCH") || !strings.Contains(stdout, "COMMIT") {
		t.Errorf("missing BRANCH/COMMIT column headers: %s", stdout)
	}

	rowFor := func(slug string) string {
		for _, line := range strings.Split(strings.TrimSpace(stdout), "\n") {
			if strings.Contains(line, slug) {
				return line
			}
		}
		return ""
	}
	bound := rowFor("bound-task")
	bare := rowFor("bare-task")
	if bound == "" || bare == "" {
		t.Fatalf("missing list rows: %s", stdout)
	}
	if !strings.Contains(bound, hash[:7]) {
		t.Errorf("bound row should show the short commit hash: %s", bound)
	}
	if !strings.Contains(bound, "feature/listed") {
		t.Errorf("bound row should show the bound branch: %s", bound)
	}
	if strings.Contains(stdout, hash[7:]) {
		t.Errorf("commit column should show only the short form: %s", stdout)
	}

	bareCells := strings.Split(bare, "│")
	if len(bareCells) != 8 {
		t.Fatalf("expected 8 columns, got %d: %s", len(bareCells), bare)
	}
	if strings.TrimSpace(bareCells[6]) != "-" || strings.TrimSpace(bareCells[7]) != "-" {
		t.Errorf("bare row branch/commit cells: got %q/%q, want -/-", strings.TrimSpace(bareCells[6]), strings.TrimSpace(bareCells[7]))
	}

	stdout, _, code = runCLI(t, dbPath, "list", "--json", "-b")
	if code != 0 {
		t.Errorf("json exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "\"commit_hash\": \""+hash+"\"") {
		t.Errorf("list json should carry the stored commit hash: %s", stdout)
	}
}

// The default list face keeps its pre-branch column set: BRANCH and COMMIT
// appear only behind -b/--branches, even for tasks carrying branch and commit
// data.
func TestCLIListDefaultColumns(t *testing.T) {
	_, dbPath, repoPath, _, _ := newTestCLI(t)

	ctx := context.Background()
	err := createBranchForCLI(ctx, repoPath, "feature/gated", "master")
	if err != nil {
		t.Fatalf("createBranch: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "feature/gated")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	hash, err := createCommitForCLI(ctx, repoPath, "Work", "gated.txt", "work")
	if err != nil {
		t.Fatalf("createCommit: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}

	runCLI(t, dbPath, "new", "Bound Task", "--brief", "B", "--desc", "D")
	runCLI(t, dbPath, "new", "Bare Task", "--brief", "B", "--desc", "D")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	boundID := tasks[0].ID
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "attach", strconv.FormatInt(boundID, 10), "feature/gated", "--commit", hash)
	if code != 0 {
		t.Fatalf("attach exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	stdout, stderr, code := runCLI(t, dbPath, "list")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	header := strings.Split(strings.TrimSpace(stdout), "\n")[0]
	for _, col := range []string{"ID", "STATUS", "EFFORT", "PRIORITY", "SLUG", "CHANGED"} {
		if !strings.Contains(header, col) {
			t.Errorf("default header missing %q: %s", col, header)
		}
	}
	if strings.Contains(header, "BRANCH") || strings.Contains(header, "COMMIT") {
		t.Errorf("default header must not carry BRANCH/COMMIT without -b: %s", header)
	}
	if strings.Contains(stdout, "feature/gated") || strings.Contains(stdout, hash[:7]) {
		t.Errorf("default table must not render branch or commit values: %s", stdout)
	}
	for _, line := range strings.Split(strings.TrimSpace(stdout), "\n") {
		if n := strings.Count(line, "│"); n != 5 {
			t.Errorf("default row should have 6 columns, got %d separators: %s", n, line)
		}
	}
}

// indexed and deleted are closed bookkeeping: the default list hides both
// while every open state (filed, implemented, merged, started) stays visible,
// -a reveals the hidden ones again, an explicit -s state filter wins over the
// hiding, and --json mirrors the table.
func TestCLIListHidesClosedBookkeepingByDefault(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Filed Task", "--brief", "B", "--desc", "D")
	runCLI(t, dbPath, "new", "Done Task", "--brief", "B", "--desc", "D")
	runCLI(t, dbPath, "new", "Merged Task", "--brief", "B", "--desc", "D")
	runCLI(t, dbPath, "new", "Started Task", "--brief", "B", "--desc", "D")
	runCLI(t, dbPath, "new", "Deleted Task", "--brief", "B", "--desc", "D")
	runCLI(t, dbPath, "new", "Indexed Task", "--brief", "B", "--desc", "D")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	statusBySlug := map[string]string{
		"filed-task":   "filed",
		"done-task":    "implemented",
		"merged-task":  "merged",
		"started-task": "started",
		"deleted-task": "deleted",
		"indexed-task": "indexed",
	}
	for _, tsk := range tasks {
		if status, ok := statusBySlug[tsk.Slug]; ok {
			if err := store.UpdateTaskStatus(tsk.ID, status); err != nil {
				t.Fatalf("UpdateTaskStatus(%s): %v", tsk.Slug, err)
			}
		}
	}
	store.Close()

	stdout, stderr, code := runCLI(t, dbPath, "list")
	if code != 0 {
		t.Fatalf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	for _, slug := range []string{"filed-task", "done-task", "merged-task", "started-task"} {
		if !strings.Contains(stdout, slug) {
			t.Errorf("default list should show %s: %s", slug, stdout)
		}
	}
	for _, slug := range []string{"indexed-task", "deleted-task"} {
		if strings.Contains(stdout, slug) {
			t.Errorf("default list should hide %s: %s", slug, stdout)
		}
	}

	stdout, _, code = runCLI(t, dbPath, "list", "-a")
	if code != 0 {
		t.Fatalf("list -a exit code: got %d, want 0", code)
	}
	for _, slug := range []string{"indexed-task", "deleted-task"} {
		if !strings.Contains(stdout, slug) {
			t.Errorf("list -a should reveal %s: %s", slug, stdout)
		}
	}

	stdout, _, code = runCLI(t, dbPath, "list", "-s", "indexed")
	if code != 0 {
		t.Fatalf("list -s indexed exit code: got %d, want 0", code)
	}
	if !strings.Contains(stdout, "indexed-task") {
		t.Errorf("-s indexed should show indexed tasks without -a: %s", stdout)
	}
	if strings.Contains(stdout, "filed-task") {
		t.Errorf("-s indexed should show only indexed tasks: %s", stdout)
	}

	stdout, _, code = runCLI(t, dbPath, "list", "-s", "deleted")
	if code != 0 {
		t.Fatalf("list -s deleted exit code: got %d, want 0", code)
	}
	if !strings.Contains(stdout, "deleted-task") {
		t.Errorf("-s deleted should show deleted tasks without -a: %s", stdout)
	}
	if strings.Contains(stdout, "filed-task") {
		t.Errorf("-s deleted should show only deleted tasks: %s", stdout)
	}

	stdout, _, code = runCLI(t, dbPath, "list", "--json")
	if code != 0 {
		t.Fatalf("list --json exit code: got %d, want 0", code)
	}
	for _, slug := range []string{"indexed-task", "deleted-task"} {
		if strings.Contains(stdout, slug) {
			t.Errorf("default list json should hide %s: %s", slug, stdout)
		}
	}
	if !strings.Contains(stdout, "merged-task") {
		t.Errorf("default list json should show merged tasks: %s", stdout)
	}

	stdout, _, code = runCLI(t, dbPath, "list", "--json", "-a")
	if code != 0 {
		t.Fatalf("list --json -a exit code: got %d, want 0", code)
	}
	for _, slug := range []string{"indexed-task", "deleted-task"} {
		if !strings.Contains(stdout, slug) {
			t.Errorf("list --json -a should reveal %s: %s", slug, stdout)
		}
	}

	stdout, _, code = runCLI(t, dbPath, "list", "--json", "-s", "indexed")
	if code != 0 {
		t.Fatalf("list --json -s indexed exit code: got %d, want 0", code)
	}
	if !strings.Contains(stdout, "indexed-task") {
		t.Errorf("list --json -s indexed should show indexed tasks: %s", stdout)
	}
}

// -h/--hide unions statuses into the default-hidden set: repeated occurrences
// and comma-separated occurrences are equivalent, -a reveals everything, an
// explicit -s filter wins, and an unknown status is a usage error naming the
// valid states.
func TestCLIListHideFlag(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Filed Task", "--brief", "B", "--desc", "D")
	runCLI(t, dbPath, "new", "Merged Task", "--brief", "B", "--desc", "D")
	runCLI(t, dbPath, "new", "Indexed Task", "--brief", "B", "--desc", "D")
	runCLI(t, dbPath, "new", "Deleted Task", "--brief", "B", "--desc", "D")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	statusBySlug := map[string]string{
		"filed-task":   "filed",
		"merged-task":  "merged",
		"indexed-task": "indexed",
		"deleted-task": "deleted",
	}
	for _, tsk := range tasks {
		if status, ok := statusBySlug[tsk.Slug]; ok {
			if err := store.UpdateTaskStatus(tsk.ID, status); err != nil {
				t.Fatalf("UpdateTaskStatus(%s): %v", tsk.Slug, err)
			}
		}
	}
	store.Close()

	// A single -h occurrence hides that status on top of the default set.
	stdout, stderr, code := runCLI(t, dbPath, "list", "-h", "merged")
	if code != 0 {
		t.Fatalf("list -h merged exit code: got %d, want 0", code)
	}
	if !strings.Contains(stdout, "filed-task") {
		t.Errorf("list -h merged should still show open rows: %s", stdout)
	}
	if strings.Contains(stdout, "merged-task") {
		t.Errorf("list -h merged should hide merged rows: %s", stdout)
	}
	if strings.Contains(stdout, "indexed-task") {
		t.Errorf("indexed stays hidden alongside -h merged: %s", stdout)
	}
	if strings.Contains(stdout, "deleted-task") {
		t.Errorf("deleted stays hidden alongside -h merged: %s", stdout)
	}

	// Repeated occurrences union into one exclusion set.
	stdout, _, code = runCLI(t, dbPath, "list", "-h", "filed", "-h", "merged")
	if code != 0 {
		t.Fatalf("list -h filed -h merged exit code: got %d, want 0", code)
	}
	if strings.Contains(stdout, "filed-task") || strings.Contains(stdout, "merged-task") {
		t.Errorf("repeated -h occurrences should union into one hidden set: %s", stdout)
	}

	// The comma-separated form equals the repeats.
	stdout, _, code = runCLI(t, dbPath, "list", "-h", "filed,merged")
	if code != 0 {
		t.Fatalf("list -h filed,merged exit code: got %d, want 0", code)
	}
	if strings.Contains(stdout, "filed-task") || strings.Contains(stdout, "merged-task") {
		t.Errorf("comma-separated -h values should hide both: %s", stdout)
	}

	// -a reveals every status, including explicitly hidden ones.
	stdout, _, code = runCLI(t, dbPath, "list", "-h", "indexed", "-a")
	if code != 0 {
		t.Fatalf("list -h indexed -a exit code: got %d, want 0", code)
	}
	if !strings.Contains(stdout, "indexed-task") {
		t.Errorf("-a should reveal indexed rows again: %s", stdout)
	}
	if !strings.Contains(stdout, "deleted-task") {
		t.Errorf("-a should reveal deleted rows again: %s", stdout)
	}

	// An explicit -s state filter wins over -h.
	stdout, _, code = runCLI(t, dbPath, "list", "-h", "indexed", "-s", "indexed")
	if code != 0 {
		t.Fatalf("list -h indexed -s indexed exit code: got %d, want 0", code)
	}
	if !strings.Contains(stdout, "indexed-task") {
		t.Errorf("-s indexed must win over -h indexed: %s", stdout)
	}

	// An unknown status is a usage error naming the valid states.
	_, stderr, code = runCLI(t, dbPath, "list", "-h", "bogus")
	if code != 1 {
		t.Errorf("list -h bogus exit code: got %d, want 1", code)
	}
	if !strings.Contains(stderr, "invalid state: bogus") {
		t.Errorf("stderr should name the invalid state: %s", stderr)
	}
	for _, want := range []string{"filed", "started", "implemented", "merged", "indexed", "deleted", "deferred", "failed", "undefined"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr should list valid state %q: %s", want, stderr)
		}
	}
}

func TestCLIListProjectFlag(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	repoPath := filepath.Join(tmpDir, "repo")

	err := os.MkdirAll(repoPath, 0o755)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	ctx := context.Background()
	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@example.com"},
		{"git", "config", "user.name", "Test User"},
		{"git", "commit", "--allow-empty", "-m", "Initial commit"},
	}
	for _, args := range cmds {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = repoPath
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", strings.Join(args, " "), err, string(out))
		}
	}

	t.Chdir(repoPath)

	runCLI(t, dbPath, "init")
	runCLI(t, dbPath, "new", "Task In Repo", "--brief", "B1", "--desc", "D1")

	tmpDir2 := t.TempDir()
	repoPath2 := filepath.Join(tmpDir2, "repo2")
	err = os.MkdirAll(repoPath2, 0o755)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	for _, args := range cmds {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = repoPath2
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", strings.Join(args, " "), err, string(out))
		}
	}

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	store.RegisterProject("repo2", repoPath2)
	store.CreateTask("repo2", "Task In Repo2", "B2", "D2", "", "")
	store.Close()

	stdout, stderr, code := runCLI(t, dbPath, "list", "-p", "repo2")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "task-in-repo2") {
		t.Errorf("missing task-in-repo2: %s", stdout)
	}
	if strings.Contains(stdout, "task-in-repo ") {
		t.Errorf("task-in-repo should be filtered out: %s", stdout)
	}
}

func TestCLIProjects(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	repoPath := filepath.Join(tmpDir, "repo")

	err := os.MkdirAll(repoPath, 0o755)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	ctx := context.Background()
	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@example.com"},
		{"git", "config", "user.name", "Test User"},
		{"git", "commit", "--allow-empty", "-m", "Initial commit"},
	}
	for _, args := range cmds {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = repoPath
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", strings.Join(args, " "), err, string(out))
		}
	}

	t.Chdir(repoPath)

	runCLI(t, dbPath, "init")

	cmd := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel")
	cmd.Dir = repoPath
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git rev-parse: %v: %s", err, string(out))
	}
	expectedProject := filepath.Base(strings.TrimSpace(string(out)))

	stdout, stderr, code := runCLI(t, dbPath, "projects")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, expectedProject) {
		t.Errorf("missing project %q: %s", expectedProject, stdout)
	}
	if !strings.Contains(stdout, "OPEN") || !strings.Contains(stdout, "CLOSED") {
		t.Errorf("missing columns: %s", stdout)
	}
}

func TestCLIProjectsJSON(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	runCLI(t, dbPath, "init")

	stdout, stderr, code := runCLI(t, dbPath, "projects", "--json")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "\"name\"") || !strings.Contains(stdout, "\"repo_path\"") || !strings.Contains(stdout, "\"open\"") || !strings.Contains(stdout, "\"closed\"") {
		t.Errorf("missing JSON fields: %s", stdout)
	}
}

func TestCLIProjectsJSONOpenCountIncludesUndefined(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	repoPath := filepath.Join(tmpDir, "repo")

	err := os.MkdirAll(repoPath, 0o755)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	ctx := context.Background()
	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@example.com"},
		{"git", "config", "user.name", "Test User"},
		{"git", "commit", "--allow-empty", "-m", "Initial commit"},
	}
	for _, args := range cmds {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = repoPath
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", strings.Join(args, " "), err, string(out))
		}
	}

	t.Chdir(repoPath)

	runCLI(t, dbPath, "init")

	// Create tasks with different statuses
	runCLI(t, dbPath, "new", "Task Filed", "--brief", "B", "--desc", "D")
	runCLI(t, dbPath, "new", "Task Started", "--brief", "B", "--desc", "D")
	runCLI(t, dbPath, "new", "Task Failed", "--brief", "B", "--desc", "D")
	runCLI(t, dbPath, "new", "Task Undefined", "--brief", "B", "--desc", "D")
	runCLI(t, dbPath, "new", "Task Merged", "--brief", "B", "--desc", "D")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	// Update statuses
	store.UpdateTaskStatus(tasks[1].ID, "started")   // Task Started
	store.UpdateTaskStatus(tasks[2].ID, "failed")    // Task Failed
	store.UpdateTaskStatus(tasks[3].ID, "undefined") // Task Undefined
	store.UpdateTaskStatus(tasks[4].ID, "merged")    // Task Merged
	store.Close()

	stdout, stderr, code := runCLI(t, dbPath, "projects", "--json")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	// open: filed, started, failed, undefined = 4
	if !strings.Contains(stdout, "\"open\":4") && !strings.Contains(stdout, "\"open\": 4") {
		t.Errorf("expected open count 4 in JSON output: %s", stdout)
	}
	// closed: merged = 1
	if !strings.Contains(stdout, "\"closed\":1") && !strings.Contains(stdout, "\"closed\": 1") {
		t.Errorf("expected closed count 1 in JSON output: %s", stdout)
	}
}

func TestCLIShow(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Full Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	taskSlug := tasks[0].Slug
	store.Close()

	stdout, stderr, code := runCLI(t, dbPath, "show", strconv.FormatInt(taskID, 10))
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "title            :") || !strings.Contains(stdout, "brief            :") || !strings.Contains(stdout, "full_desc        :") {
		t.Errorf("missing fields: %s", stdout)
	}

	stdout, stderr, code = runCLI(t, dbPath, "show", taskSlug)
	if code != 0 {
		t.Errorf("exit code (slug): got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "title            :") || !strings.Contains(stdout, "brief            :") || !strings.Contains(stdout, "full_desc        :") {
		t.Errorf("missing fields (slug): %s", stdout)
	}
}

func TestCLIShowJSON(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Full Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	stdout, stderr, code := runCLI(t, dbPath, "show", strconv.FormatInt(taskID, 10), "--json")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	expectedFields := []string{"\"id\"", "\"uuid\"", "\"project\"", "\"slug\"", "\"title\"", "\"brief\"", "\"full_desc\"", "\"status\"", "\"branch\"", "\"commit_hash\"", "\"date_filed\"", "\"changed_status_at\"", "\"effort\""}
	for _, field := range expectedFields {
		if !strings.Contains(stdout, field) {
			t.Errorf("missing JSON field %s: %s", field, stdout)
		}
	}
}

func TestCLIShowProjectFlag(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	repoPath := filepath.Join(tmpDir, "repo")

	err := os.MkdirAll(repoPath, 0o755)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	ctx := context.Background()
	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@example.com"},
		{"git", "config", "user.name", "Test User"},
		{"git", "commit", "--allow-empty", "-m", "Initial commit"},
	}
	for _, args := range cmds {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = repoPath
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", strings.Join(args, " "), err, string(out))
		}
	}

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	store.RegisterProject("repo", repoPath)
	store.CreateTask("repo", "Test Task", "Brief", "Full Desc", "", "")
	store.Close()

	t.Chdir(tmpDir)

	stdout, stderr, code := runCLI(t, dbPath, "show", "1", "-p", "repo")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "title            :") || !strings.Contains(stdout, "brief            :") || !strings.Contains(stdout, "full_desc        :") {
		t.Errorf("missing fields: %s", stdout)
	}
}

func TestCLISetTitle(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Old Title", "--brief", "Brief", "--desc", "Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "set", strconv.FormatInt(taskID, 10), "--title", "New Title")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(taskID)
	store.Close()

	if task.Title != "New Title" {
		t.Errorf("title not updated: %q", task.Title)
	}
	if task.Slug != "new-title" {
		t.Errorf("slug not reslugged: %q", task.Slug)
	}
}

func TestCLISetBrief(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Title", "--brief", "Old Brief", "--desc", "Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "set", strconv.FormatInt(taskID, 10), "--brief", "New Brief")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(taskID)
	store.Close()

	if task.Brief != "New Brief" {
		t.Errorf("brief not updated: %q", task.Brief)
	}
}

func TestCLISetEffortCustom(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Title", "--brief", "Brief", "--desc", "Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "set", strconv.FormatInt(taskID, 10), "--effort", "sprint-critical")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(taskID)
	store.Close()

	if task.Effort != "sprint-critical" {
		t.Errorf("custom effort not stored verbatim: %q", task.Effort)
	}
}

func TestCLISetEffortReset(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Title", "--brief", "Brief", "--desc", "Desc", "--effort", "high")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "set", strconv.FormatInt(taskID, 10), "--effort", "-")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(taskID)
	store.Close()

	if task.Effort != "" {
		t.Errorf("reset effort should store unset, got %q", task.Effort)
	}
	if task.EffectiveEffort() != "low" {
		t.Errorf("reset effort should read low, got %q", task.EffectiveEffort())
	}

	stdout, stderr, code := runCLI(t, dbPath, "show", strconv.FormatInt(taskID, 10), "--json")
	if code != 0 {
		t.Errorf("exit code (show json): got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "\"effort\": \"low\"") {
		t.Errorf("show json should report low after reset: %s", stdout)
	}
	if strings.Contains(stdout, "group_path") {
		t.Errorf("group_path should not appear in json output: %s", stdout)
	}
}

// set --priority writes the value (custom verbatim); set --priority - resets
// to unset, which shows and lists read back as low.
func TestCLISetPriority(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Title", "--brief", "Brief", "--desc", "Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "set", strconv.FormatInt(taskID, 10), "--priority", "asap")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(taskID)
	store.Close()

	if task.Priority != "asap" {
		t.Errorf("custom priority not stored verbatim: got %q, want asap", task.Priority)
	}

	_, stderr, code = runCLI(t, dbPath, "set", strconv.FormatInt(taskID, 10), "--priority", "-")
	if code != 0 {
		t.Errorf("exit code (reset): got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ = store.GetTaskByID(taskID)
	store.Close()

	if task.Priority != "" {
		t.Errorf("reset priority should store unset, got %q", task.Priority)
	}
	if task.EffectivePriority() != "low" {
		t.Errorf("reset priority should read low, got %q", task.EffectivePriority())
	}

	stdout, stderr, code := runCLI(t, dbPath, "show", strconv.FormatInt(taskID, 10), "--json")
	if code != 0 {
		t.Errorf("exit code (show json): got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "\"priority\": \"low\"") {
		t.Errorf("show json should report low after reset: %s", stdout)
	}
}

func TestCLISetTitleCollision(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Task One", "--brief", "B1", "--desc", "D1")
	runCLI(t, dbPath, "new", "Task Two", "--brief", "B2", "--desc", "D2")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	var taskTwoID int64
	for _, tsk := range tasks {
		if tsk.Slug == "task-two" {
			taskTwoID = tsk.ID
			break
		}
	}
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "set", strconv.FormatInt(taskTwoID, 10), "--title", "Task One")
	if code != 1 {
		t.Errorf("exit code: got %d, want 1", code)
	}
	if !strings.Contains(stderr, "duplicate slug") {
		t.Errorf("stderr: %s", stderr)
	}
}

func TestCLISetProjectFlag(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	repoPath := filepath.Join(tmpDir, "repo")

	err := os.MkdirAll(repoPath, 0o755)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	ctx := context.Background()
	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@example.com"},
		{"git", "config", "user.name", "Test User"},
		{"git", "commit", "--allow-empty", "-m", "Initial commit"},
	}
	for _, args := range cmds {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = repoPath
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", strings.Join(args, " "), err, string(out))
		}
	}

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	store.RegisterProject("repo", repoPath)
	store.CreateTask("repo", "Test Task", "Brief", "Desc", "", "")
	store.Close()

	t.Chdir(tmpDir)

	_, stderr, code := runCLI(t, dbPath, "set", "1", "--title", "New Title", "-p", "repo")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(1)
	store.Close()

	if task.Title != "New Title" {
		t.Errorf("title not updated: %q", task.Title)
	}
	if task.Slug != "new-title" {
		t.Errorf("slug not reslugged: %q", task.Slug)
	}
}

func TestCLIState(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "state", strconv.FormatInt(taskID, 10), "implemented")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(taskID)
	store.Close()

	if task.Status != "implemented" {
		t.Errorf("status: %q", task.Status)
	}
}

func TestCLIStateStarted(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	beforeState := time.Now().Unix()
	_, stderr, code := runCLI(t, dbPath, "state", strconv.FormatInt(taskID, 10), "started")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(taskID)
	store.Close()

	if task.Status != "started" {
		t.Errorf("status: %q", task.Status)
	}
	if task.ChangedStatusAt < beforeState {
		t.Errorf("changed_status_at should be stamped: %d < %d", task.ChangedStatusAt, beforeState)
	}
}

func TestCLIStateFailed(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	beforeState := time.Now().Unix()
	_, stderr, code := runCLI(t, dbPath, "state", strconv.FormatInt(taskID, 10), "failed")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(taskID)
	store.Close()

	if task.Status != "failed" {
		t.Errorf("status: %q", task.Status)
	}
	if task.ChangedStatusAt < beforeState {
		t.Errorf("changed_status_at should be stamped: %d < %d", task.ChangedStatusAt, beforeState)
	}
}

func TestCLIStateUndefined(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "state", strconv.FormatInt(taskID, 10), "undefined")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(taskID)
	store.Close()

	if task.Status != "undefined" {
		t.Errorf("status: got %q, want %q", task.Status, "undefined")
	}
}

func TestCLIStateInvalid(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "state", strconv.FormatInt(taskID, 10), "invalid")
	if code != 1 {
		t.Errorf("exit code: got %d, want 1", code)
	}
	if !strings.Contains(stderr, "invalid state") {
		t.Errorf("stderr missing 'invalid state': %s", stderr)
	}
	// Error message should include the updated list of valid states including "undefined"
	if !strings.Contains(stderr, "undefined") {
		t.Errorf("stderr should list 'undefined' as valid state: %s", stderr)
	}
}

func TestCLIStateResurrectDeleted(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	runCLI(t, dbPath, "state", strconv.FormatInt(taskID, 10), "deleted")
	runCLI(t, dbPath, "state", strconv.FormatInt(taskID, 10), "filed")

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(taskID)
	store.Close()

	if task.Status != "filed" {
		t.Errorf("resurrect failed: %q", task.Status)
	}
}

func TestCLIStateProjectFlag(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	repoPath := filepath.Join(tmpDir, "repo")

	err := os.MkdirAll(repoPath, 0o755)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	ctx := context.Background()
	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@example.com"},
		{"git", "config", "user.name", "Test User"},
		{"git", "commit", "--allow-empty", "-m", "Initial commit"},
	}
	for _, args := range cmds {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = repoPath
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", strings.Join(args, " "), err, string(out))
		}
	}

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	store.RegisterProject("repo", repoPath)
	store.CreateTask("repo", "Test Task", "Brief", "Desc", "", "")
	store.Close()

	t.Chdir(tmpDir)

	_, stderr, code := runCLI(t, dbPath, "state", "1", "implemented", "-p", "repo")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(1)
	store.Close()

	if task.Status != "implemented" {
		t.Errorf("status: %q", task.Status)
	}
}

func TestCLIAttach(t *testing.T) {
	_, dbPath, repoPath, _, _ := newTestCLI(t)

	ctx := context.Background()
	err := createBranchForCLI(ctx, repoPath, "feature/test", "master")
	if err != nil {
		t.Fatalf("createBranch: %v", err)
	}

	runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "attach", strconv.FormatInt(taskID, 10), "feature/test")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(taskID)
	store.Close()

	if task.Branch != "feature/test" {
		t.Errorf("branch: %q", task.Branch)
	}
}

func TestCLIAttachBranchNotFound(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "attach", strconv.FormatInt(taskID, 10), "nonexistent")
	if code != 1 {
		t.Errorf("exit code: got %d, want 1", code)
	}
	if !strings.Contains(stderr, "branch not found") {
		t.Errorf("stderr: %s", stderr)
	}
}

func TestCLIAttachProjectFlag(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	repoPath := filepath.Join(tmpDir, "repo")

	err := os.MkdirAll(repoPath, 0o755)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	ctx := context.Background()
	cmds := [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@example.com"},
		{"git", "config", "user.name", "Test User"},
		{"git", "commit", "--allow-empty", "-m", "Initial commit"},
	}
	for _, args := range cmds {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = repoPath
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", strings.Join(args, " "), err, string(out))
		}
	}

	err = createBranchForCLI(ctx, repoPath, "feature/attach", "master")
	if err != nil {
		t.Fatalf("createBranch: %v", err)
	}

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	store.RegisterProject("repo", repoPath)
	store.CreateTask("repo", "Test Task", "Brief", "Desc", "", "")
	store.Close()

	t.Chdir(tmpDir)

	_, stderr, code := runCLI(t, dbPath, "attach", "1", "feature/attach", "-p", "repo")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(1)
	store.Close()

	if task.Branch != "feature/attach" {
		t.Errorf("branch: %q", task.Branch)
	}
}

func TestCLIAttachCommitFlag(t *testing.T) {
	_, dbPath, repoPath, _, _ := newTestCLI(t)

	ctx := context.Background()
	err := createBranchForCLI(ctx, repoPath, "feature/committed", "master")
	if err != nil {
		t.Fatalf("createBranch: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "feature/committed")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	hash, err := createCommitForCLI(ctx, repoPath, "Work", "feature.txt", "work")
	if err != nil {
		t.Fatalf("createCommit: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}
	err = createBranchForCLI(ctx, repoPath, "feature/rebind", "master")
	if err != nil {
		t.Fatalf("createBranch 2: %v", err)
	}

	runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "attach", strconv.FormatInt(taskID, 10), "feature/committed", "--commit", hash)
	if code != 0 {
		t.Fatalf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(taskID)
	store.Close()

	if task.Branch != "feature/committed" {
		t.Errorf("branch: got %q, want feature/committed", task.Branch)
	}
	if task.CommitHash != hash {
		t.Errorf("commit hash: got %q, want %q", task.CommitHash, hash)
	}

	// Rebinding without --commit leaves the stored hash untouched.
	_, stderr, code = runCLI(t, dbPath, "attach", strconv.FormatInt(taskID, 10), "feature/rebind")
	if code != 0 {
		t.Fatalf("rebind exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ = store.GetTaskByID(taskID)
	store.Close()

	if task.Branch != "feature/rebind" {
		t.Errorf("rebound branch: got %q, want feature/rebind", task.Branch)
	}
	if task.CommitHash != hash {
		t.Errorf("hash must survive a rebind without --commit: got %q, want %q", task.CommitHash, hash)
	}

	// A given hash is stored trimmed.
	_, stderr, code = runCLI(t, dbPath, "attach", strconv.FormatInt(taskID, 10), "feature/rebind", "--commit", "  "+hash+"  ")
	if code != 0 {
		t.Fatalf("trimmed-attach exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ = store.GetTaskByID(taskID)
	store.Close()

	if task.CommitHash != hash {
		t.Errorf("hash should be stored trimmed: got %q, want %q", task.CommitHash, hash)
	}
}

func TestCLIDefer(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "defer", strconv.FormatInt(taskID, 10))
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(taskID)
	store.Close()

	if task.Status != "deferred" {
		t.Errorf("status: %q", task.Status)
	}
}

func TestCLIDelete(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "delete", strconv.FormatInt(taskID, 10))
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(taskID)
	store.Close()

	if task.Status != "deleted" {
		t.Errorf("status: %q", task.Status)
	}
}

func TestCLIIndex(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "index", strconv.FormatInt(taskID, 10))
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(taskID)
	store.Close()

	if task.Status != "indexed" {
		t.Errorf("status: %q", task.Status)
	}
}

func TestCLIPrune(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Full Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "prune", strconv.FormatInt(taskID, 10))
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(taskID)
	store.Close()

	if task.FullDesc != "" {
		t.Errorf("full_desc not cleared: %q", task.FullDesc)
	}
	if task.Brief != "Brief" {
		t.Errorf("brief should be kept: %q", task.Brief)
	}
}

func TestCLIBranches(t *testing.T) {
	_, dbPath, repoPath, _, _ := newTestCLI(t)

	ctx := context.Background()
	err := createBranchForCLI(ctx, repoPath, "feature/one", "master")
	if err != nil {
		t.Fatalf("createBranch: %v", err)
	}
	err = createBranchForCLI(ctx, repoPath, "feature/two", "master")
	if err != nil {
		t.Fatalf("createBranch: %v", err)
	}

	runCLI(t, dbPath, "new", "Task One", "--brief", "B1", "--desc", "D1")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	store.UpdateTaskBranch(tasks[0].ID, "feature/one")
	store.Close()

	stdout, stderr, code := runCLI(t, dbPath, "branches")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "feature/one") || !strings.Contains(stdout, "feature/two") || !strings.Contains(stdout, "master") {
		t.Errorf("missing branches: %s", stdout)
	}
	if !strings.Contains(stdout, "task-one") {
		t.Errorf("missing bound task: %s", stdout)
	}
}

func TestCLIGrade(t *testing.T) {
	_, dbPath, repoPath, _, _ := newTestCLI(t)

	ctx := context.Background()
	_, err := createCommitForCLI(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranchForCLI(ctx, repoPath, "feature/graded", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "feature/graded")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	_, err = createCommitForCLI(ctx, repoPath, "Work", "feature.txt", "work")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}
	err = mergeBranchForCLI(ctx, repoPath, "feature/graded", "Merge graded")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	runCLI(t, dbPath, "new", "Graded Task", "--brief", "B", "--desc", "D")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	store.UpdateTaskBranch(tasks[0].ID, "feature/graded")
	store.UpdateTaskStatus(tasks[0].ID, "implemented")
	store.Close()

	stdout, stderr, code := runCLI(t, dbPath, "grade")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "merged") {
		t.Errorf("missing merged status: %s", stdout)
	}
}

// TestCLIGradeHashFallbackMerges pins the full fix through the CLI face: a
// task attached to a branch (with its tip hash recorded) whose branch is
// swept after the work lands in master grades merged and exits 0, instead of
// sitting at implemented forever.
func TestCLIGradeHashFallbackMerges(t *testing.T) {
	_, dbPath, repoPath, _, _ := newTestCLI(t)

	ctx := context.Background()
	_, err := createCommitForCLI(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranchForCLI(ctx, repoPath, "feat/swept", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "feat/swept")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	hash, err := createCommitForCLI(ctx, repoPath, "Work", "feature.txt", "work")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}
	err = mergeBranchForCLI(ctx, repoPath, "feat/swept", "Merge feat/swept")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	runCLI(t, dbPath, "new", "Swept Task", "--brief", "B", "--desc", "D")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	// Attach while the branch still exists, then it gets swept.
	_, stderr, code := runCLI(t, dbPath, "attach", strconv.FormatInt(taskID, 10), "feat/swept", "--commit", hash)
	if code != 0 {
		t.Fatalf("attach exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	store.UpdateTaskStatus(taskID, "implemented")
	store.Close()

	if err := deleteBranchForCLI(ctx, repoPath, "feat/swept"); err != nil {
		t.Fatalf("delete branch: %v", err)
	}

	stdout, stderr, code := runCLI(t, dbPath, "grade")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0 (hash fallback should merge), stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "merged") {
		t.Errorf("missing merged status: %s", stdout)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(taskID)
	store.Close()

	if task.Status != "merged" {
		t.Errorf("task status: got %q, want merged", task.Status)
	}
}

func TestCLIGradeTaskRef(t *testing.T) {
	_, dbPath, repoPath, _, _ := newTestCLI(t)

	ctx := context.Background()
	_, err := createCommitForCLI(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranchForCLI(ctx, repoPath, "feature/graded", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "feature/graded")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	_, err = createCommitForCLI(ctx, repoPath, "Work", "feature.txt", "work")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}
	err = mergeBranchForCLI(ctx, repoPath, "feature/graded", "Merge graded")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	runCLI(t, dbPath, "new", "Graded Task", "--brief", "B", "--desc", "D")
	runCLI(t, dbPath, "new", "Other Task", "--brief", "B", "--desc", "D")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	store.UpdateTaskBranch(tasks[0].ID, "feature/graded")
	store.UpdateTaskStatus(tasks[0].ID, "implemented")
	taskSlug := tasks[0].Slug
	store.Close()

	stdout, stderr, code := runCLI(t, dbPath, "grade", taskSlug)
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "merged") {
		t.Errorf("missing merged status: %s", stdout)
	}
}

func TestCLIGradeBranchFlag(t *testing.T) {
	_, dbPath, repoPath, _, _ := newTestCLI(t)

	ctx := context.Background()
	_, err := createCommitForCLI(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranchForCLI(ctx, repoPath, "custom-base", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "custom-base")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	_, err = createCommitForCLI(ctx, repoPath, "Custom base commit", "custom.txt", "custom")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}

	err = createBranchForCLI(ctx, repoPath, "feature/explicit", "custom-base")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "feature/explicit")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	_, err = createCommitForCLI(ctx, repoPath, "Feature work", "feature.txt", "work")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "custom-base")
	if err != nil {
		t.Fatalf("checkout custom-base: %v", err)
	}
	err = mergeBranchForCLI(ctx, repoPath, "feature/explicit", "Merge explicit")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	err = checkoutBranchForCLI(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}

	runCLI(t, dbPath, "new", "Explicit Target", "--brief", "B", "--desc", "D")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	store.UpdateTaskBranch(tasks[0].ID, "feature/explicit")
	store.UpdateTaskStatus(tasks[0].ID, "implemented")
	store.Close()

	stdout, stderr, code := runCLI(t, dbPath, "grade", "-b", "custom-base")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "merged") {
		t.Errorf("missing merged status with -b flag: %s", stdout)
	}
}

func TestCLIGradeDefaultFlag(t *testing.T) {
	_, dbPath, repoPath, _, _ := newTestCLI(t)

	ctx := context.Background()
	_, err := createCommitForCLI(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranchForCLI(ctx, repoPath, "feature/autodetect", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "feature/autodetect")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	_, err = createCommitForCLI(ctx, repoPath, "Work", "feature.txt", "work")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}
	err = mergeBranchForCLI(ctx, repoPath, "feature/autodetect", "Merge autodetect")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	runCLI(t, dbPath, "new", "Auto Detect", "--brief", "B", "--desc", "D")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	store.UpdateTaskBranch(tasks[0].ID, "feature/autodetect")
	store.UpdateTaskStatus(tasks[0].ID, "implemented")
	store.Close()

	stdout, stderr, code := runCLI(t, dbPath, "grade", "-d")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "merged") {
		t.Errorf("missing merged status with -d flag: %s", stdout)
	}
}

func TestCLIGradeJSON(t *testing.T) {
	_, dbPath, repoPath, _, _ := newTestCLI(t)

	ctx := context.Background()
	_, err := createCommitForCLI(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranchForCLI(ctx, repoPath, "feature/json", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "feature/json")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	_, err = createCommitForCLI(ctx, repoPath, "Work", "feature.txt", "work")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}
	err = mergeBranchForCLI(ctx, repoPath, "feature/json", "Merge json")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	runCLI(t, dbPath, "new", "JSON Task", "--brief", "B", "--desc", "D")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	store.UpdateTaskBranch(tasks[0].ID, "feature/json")
	store.UpdateTaskStatus(tasks[0].ID, "implemented")
	store.Close()

	stdout, stderr, code := runCLI(t, dbPath, "grade", "--json")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	expectedFields := []string{"\"task_id\"", "\"task_slug\"", "\"branch\"", "\"merged\"", "\"message\"", "\"tip_sha\"", "\"base_sha\""}
	for _, field := range expectedFields {
		if !strings.Contains(stdout, field) {
			t.Errorf("missing JSON field %s: %s", field, stdout)
		}
	}
}

func TestCLIGradeClosedStateUntouched(t *testing.T) {
	_, dbPath, repoPath, _, _ := newTestCLI(t)

	ctx := context.Background()
	_, err := createCommitForCLI(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranchForCLI(ctx, repoPath, "feature/closed", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "feature/closed")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	_, err = createCommitForCLI(ctx, repoPath, "Work", "feature.txt", "work")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}
	err = mergeBranchForCLI(ctx, repoPath, "feature/closed", "Merge closed")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	runCLI(t, dbPath, "new", "Closed Task", "--brief", "B", "--desc", "D")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	store.UpdateTaskBranch(tasks[0].ID, "feature/closed")
	store.UpdateTaskStatus(tasks[0].ID, "indexed")
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "grade")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(tasks[0].ID)
	store.Close()

	if task.Status != "indexed" {
		t.Errorf("closed state should not be regraded: %q", task.Status)
	}
}

func TestCLIGradeMergedStateUntouched(t *testing.T) {
	_, dbPath, repoPath, _, _ := newTestCLI(t)

	ctx := context.Background()
	_, err := createCommitForCLI(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranchForCLI(ctx, repoPath, "feature/merged", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "feature/merged")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	_, err = createCommitForCLI(ctx, repoPath, "Work", "feature.txt", "work")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}
	err = mergeBranchForCLI(ctx, repoPath, "feature/merged", "Merge merged")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	runCLI(t, dbPath, "new", "Merged Task", "--brief", "B", "--desc", "D")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	store.UpdateTaskBranch(tasks[0].ID, "feature/merged")
	store.UpdateTaskStatus(tasks[0].ID, "merged")
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "grade")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(tasks[0].ID)
	store.Close()

	if task.Status != "merged" {
		t.Errorf("merged state should not be regraded: %q", task.Status)
	}
}

func TestCLIGradeDeletedStateUntouched(t *testing.T) {
	_, dbPath, repoPath, _, _ := newTestCLI(t)

	ctx := context.Background()
	_, err := createCommitForCLI(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranchForCLI(ctx, repoPath, "feature/deleted", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "feature/deleted")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	_, err = createCommitForCLI(ctx, repoPath, "Work", "feature.txt", "work")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}
	err = mergeBranchForCLI(ctx, repoPath, "feature/deleted", "Merge deleted")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	runCLI(t, dbPath, "new", "Deleted Task", "--brief", "B", "--desc", "D")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	store.UpdateTaskBranch(tasks[0].ID, "feature/deleted")
	store.UpdateTaskStatus(tasks[0].ID, "deleted")
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "grade")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(tasks[0].ID)
	store.Close()

	if task.Status != "deleted" {
		t.Errorf("deleted state should not be regraded: %q", task.Status)
	}
}

func TestCLIErrorPrefix(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	_, stderr, code := runCLI(t, dbPath, "new")
	if code != 1 {
		t.Errorf("exit code: got %d, want 1", code)
	}
	if !strings.HasPrefix(stderr, "labyrinth:") {
		t.Errorf("error should be prefixed with 'labyrinth:': %s", stderr)
	}
}

func TestCLINonRepoProjectAttach(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	store.RegisterProject("nonrepo", "")
	store.CreateTask("nonrepo", "Task", "B", "D", "", "")
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "attach", "1", "some-branch", "-p", "nonrepo")
	if code != 1 {
		t.Errorf("exit code: got %d, want 1", code)
	}
	if !strings.Contains(stderr, "no repo registered for project") {
		t.Errorf("stderr: %s", stderr)
	}
}

func TestCLINonRepoProjectBranches(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	store.RegisterProject("nonrepo", "")
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "branches", "-p", "nonrepo")
	if code != 1 {
		t.Errorf("exit code: got %d, want 1", code)
	}
	if !strings.Contains(stderr, "no repo registered for project") {
		t.Errorf("stderr: %s", stderr)
	}
}

func TestCLINonRepoProjectGrade(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	store.RegisterProject("nonrepo", "")
	store.CreateTask("nonrepo", "Task", "B", "D", "", "")
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "grade", "-p", "nonrepo")
	if code != 1 {
		t.Errorf("exit code: got %d, want 1", code)
	}
	if !strings.Contains(stderr, "no repo registered for project") {
		t.Errorf("stderr: %s", stderr)
	}
}

func TestCLINonRepoProjectStateCommandsWork(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	store.RegisterProject("nonrepo", "")
	store.CreateTask("nonrepo", "Task", "B", "D", "", "")
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "state", "1", "implemented", "-p", "nonrepo")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(1)
	store.Close()

	if task.Status != "implemented" {
		t.Errorf("state command should work on non-repo project: %q", task.Status)
	}
}

func TestCLIEditNoEditor(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	for _, editor := range []string{"", " ", "\t"} {
		t.Setenv("EDITOR", editor)

		_, stderr, code := runCLI(t, dbPath, "edit", strconv.FormatInt(taskID, 10))
		if code != 1 {
			t.Errorf("EDITOR %q: exit code: got %d, want 1", editor, code)
		}
		if !strings.Contains(stderr, "$EDITOR not set") {
			t.Errorf("EDITOR %q: stderr: %s", editor, stderr)
		}

		store, _, err := lstore.OpenStore(dbPath)
		if err != nil {
			t.Fatalf("OpenStore: %v", err)
		}
		task, _ := store.GetTaskByID(taskID)
		store.Close()

		if task.FullDesc != "Desc" {
			t.Errorf("EDITOR %q: full_desc changed: %q", editor, task.FullDesc)
		}
	}
}

func TestCLIEditMultiWordEditor(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Desc")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.Close()

	scriptPath := filepath.Join(t.TempDir(), "fake-editor.sh")
	if err := os.WriteFile(scriptPath, []byte("#!/bin/sh\nprintf 'edited by multiword editor' > \"$2\"\n"), 0o755); err != nil {
		t.Fatalf("write editor script: %v", err)
	}

	t.Setenv("EDITOR", scriptPath+" --flag")

	_, stderr, code := runCLI(t, dbPath, "edit", strconv.FormatInt(taskID, 10))
	if code != 0 {
		t.Fatalf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(taskID)
	store.Close()

	if task.FullDesc != "edited by multiword editor" {
		t.Errorf("full_desc: got %q, want %q", task.FullDesc, "edited by multiword editor")
	}
}

func TestCLICompletions(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	_, stderr, code := runCLI(t, dbPath, "completions", "bash")
	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	stdout := buf.String()

	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "_labyrinth_complete") {
		t.Errorf("missing bash completion: %s", stdout)
	}

	r, w, _ = os.Pipe()
	os.Stdout = w
	_, stderr, code = runCLI(t, dbPath, "completions", "zsh")
	w.Close()
	os.Stdout = oldStdout
	buf.Reset()
	_, _ = io.Copy(&buf, r)
	stdout = buf.String()

	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "#compdef labyrinth") {
		t.Errorf("missing zsh completion: %s", stdout)
	}

	r, w, _ = os.Pipe()
	os.Stdout = w
	_, stderr, code = runCLI(t, dbPath, "completions", "fish")
	w.Close()
	os.Stdout = oldStdout
	buf.Reset()
	_, _ = io.Copy(&buf, r)
	stdout = buf.String()

	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "__labyrinth_complete") {
		t.Errorf("missing fish completion: %s", stdout)
	}
}

func TestCLIAmbiguousRef(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	runCLI(t, dbPath, "new", "Task Alpha", "--brief", "B1", "--desc", "D1")
	runCLI(t, dbPath, "new", "Task Beta", "--brief", "B2", "--desc", "D2")

	_, stderr, code := runCLI(t, dbPath, "show", "task")
	if code != 1 {
		t.Errorf("exit code: got %d, want 1", code)
	}
	if !strings.Contains(stderr, "ambiguous task reference") {
		t.Errorf("stderr: %s", stderr)
	}
	if !strings.Contains(stderr, "task-alpha") || !strings.Contains(stderr, "task-beta") {
		t.Errorf("stderr should list candidates: %s", stderr)
	}
}

func TestCLINewNoRepoNoProject(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	nonRepoDir := filepath.Join(tmpDir, "notarepo")
	err := os.MkdirAll(nonRepoDir, 0o755)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	t.Chdir(nonRepoDir)

	_, stderr, code := runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Desc")
	if code != 1 {
		t.Errorf("exit code: got %d, want 1, stderr: %s", code, stderr)
	}
	if !strings.Contains(stderr, "no project: run labyrinth init inside a repo, or pass -p <project>") {
		t.Errorf("stderr: %s", stderr)
	}
}

func TestCLIUnknownProject(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	_, stderr, code := runCLI(t, dbPath, "new", "Test Task", "--brief", "Brief", "--desc", "Desc", "-p", "unknown")
	if code != 1 {
		t.Errorf("exit code: got %d, want 1, stderr: %s", code, stderr)
	}
	if !strings.Contains(stderr, "unknown project: unknown — run labyrinth init in the repo, or pass -p <project>") {
		t.Errorf("stderr: %s", stderr)
	}
}

func TestCLIGradeMutualExclusion(t *testing.T) {
	_, dbPath, repoPath, _, _ := newTestCLI(t)

	ctx := context.Background()
	_, err := createCommitForCLI(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranchForCLI(ctx, repoPath, "feature/test", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "feature/test")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	_, err = createCommitForCLI(ctx, repoPath, "Work", "feature.txt", "work")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}
	err = mergeBranchForCLI(ctx, repoPath, "feature/test", "Merge test")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	runCLI(t, dbPath, "new", "Test Task", "--brief", "B", "--desc", "D")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	store.UpdateTaskBranch(tasks[0].ID, "feature/test")
	store.UpdateTaskStatus(tasks[0].ID, "implemented")
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "grade", "-d", "-b", "master")
	if code != 1 {
		t.Errorf("exit code: got %d, want 1, stderr: %s", code, stderr)
	}
	if !strings.Contains(stderr, "-d/--default and -b/--branch are mutually exclusive") {
		t.Errorf("stderr: %s", stderr)
	}
}

func TestCLIPruneNoArgs(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Title", "Brief", "Full Description", "", "")
	store.UpdateTaskStatus(created.ID, "merged")
	past := time.Now().Add(-15 * 24 * time.Hour).Unix()
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("setup db: %v", err)
	}
	_, err = db.Exec(`UPDATE tasks SET changed_status_at = ? WHERE id = ?`, past, created.ID)
	db.Close()
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "prune", "-p", "testproj")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stderr, "pruned 1 task(s) past retention") {
		t.Errorf("stderr should show pruned count: %s", stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(created.ID)
	store.Close()

	if task.FullDesc != "" {
		t.Errorf("full_desc should be cleared: %q", task.FullDesc)
	}
	if task.Brief != "Brief" {
		t.Errorf("brief should be kept: %q", task.Brief)
	}
}

func TestCLIPruneExplicitTask(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Title", "Brief", "Full Description", "", "")
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "prune", "-p", "testproj", strconv.FormatInt(created.ID, 10))
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}
	if !strings.Contains(stderr, "pruned 1 task(s)") {
		t.Errorf("stderr should show pruned count: %s", stderr)
	}
	if strings.Contains(stderr, "past retention") {
		t.Errorf("explicit prune message should not say past retention: %s", stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(created.ID)
	store.Close()

	if task.FullDesc != "" {
		t.Errorf("full_desc should be cleared: %q", task.FullDesc)
	}
}

func TestCLIPruneEmptyRef(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	store.RegisterProject("testproj", "/path/to/repo")
	created, _ := store.CreateTask("testproj", "Title", "Brief", "Full Description", "", "")
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "prune", "", "-p", "testproj")
	if code != 1 {
		t.Errorf("exit code: got %d, want 1, stderr: %s", code, stderr)
	}
	if !strings.Contains(stderr, "task not found") {
		t.Errorf("stderr: %s", stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(created.ID)
	store.Close()

	if task.FullDesc != "Full Description" {
		t.Errorf("full_desc should be intact: %q", task.FullDesc)
	}
}

func TestCLIGradeVerifyDBState(t *testing.T) {
	_, dbPath, repoPath, _, _ := newTestCLI(t)

	ctx := context.Background()
	_, err := createCommitForCLI(ctx, repoPath, "Initial", "file.txt", "initial")
	if err != nil {
		t.Fatalf("create commit: %v", err)
	}

	err = createBranchForCLI(ctx, repoPath, "feature/verify", "master")
	if err != nil {
		t.Fatalf("create branch: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "feature/verify")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	_, err = createCommitForCLI(ctx, repoPath, "Work", "feature.txt", "work")
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	err = checkoutBranchForCLI(ctx, repoPath, "master")
	if err != nil {
		t.Fatalf("checkout master: %v", err)
	}
	err = mergeBranchForCLI(ctx, repoPath, "feature/verify", "Merge verify")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}

	runCLI(t, dbPath, "new", "Verify Task", "--brief", "B", "--desc", "D")

	store, _, err := lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	tasks, _ := store.ListTasks("repo", "", "", false)
	taskID := tasks[0].ID
	store.UpdateTaskBranch(taskID, "feature/verify")
	store.UpdateTaskStatus(taskID, "implemented")
	beforeGrade := time.Now().Unix()
	store.Close()

	_, stderr, code := runCLI(t, dbPath, "grade")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0, stderr: %s", code, stderr)
	}

	store, _, err = lstore.OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	task, _ := store.GetTaskByID(taskID)
	store.Close()

	if task.Status != "merged" {
		t.Errorf("status should be merged: %q", task.Status)
	}
	if task.ChangedStatusAt < beforeGrade {
		t.Errorf("changed_status_at should be updated: %d < %d", task.ChangedStatusAt, beforeGrade)
	}
}

func TestCLIVersionLong(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	stdout, stderr, code := runCLI(t, dbPath, "--version")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0", code)
	}
	if strings.TrimSpace(stdout) == "" {
		t.Errorf("version output: %s", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr should be empty: %s", stderr)
	}
}

func TestCLIVersionPosition0(t *testing.T) {
	_, dbPath, _, _, _ := newTestCLI(t)

	stdout, stderr, code := runCLI(t, dbPath, "-v", "new", "Test Task", "--brief", "B", "--desc", "D")
	if code != 0 {
		t.Errorf("exit code: got %d, want 0", code)
	}
	if strings.TrimSpace(stdout) == "" {
		t.Errorf("version output: %s", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr should be empty: %s", stderr)
	}
}

func createCommitForCLI(ctx context.Context, repoPath, message, fileName, content string) (string, error) {
	filePath := filepath.Join(repoPath, fileName)
	if err := os.WriteFile(filePath, []byte(content), 0o644); err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "git", "add", fileName)
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("git add: %w: %s", err, string(out))
	}
	cmd = exec.CommandContext(ctx, "git", "commit", "-m", message)
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("git commit: %w: %s", err, string(out))
	}
	return git.RevParse(ctx, repoPath, "HEAD")
}

func createBranchForCLI(ctx context.Context, repoPath, branchName, startPoint string) error {
	cmd := exec.CommandContext(ctx, "git", "branch", branchName, startPoint)
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git branch: %w: %s", err, string(out))
	}
	return nil
}

func checkoutBranchForCLI(ctx context.Context, repoPath, branchName string) error {
	cmd := exec.CommandContext(ctx, "git", "checkout", branchName)
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git checkout: %w: %s", err, string(out))
	}
	return nil
}

func mergeBranchForCLI(ctx context.Context, repoPath, branchName, message string) error {
	cmd := exec.CommandContext(ctx, "git", "merge", "--no-ff", branchName, "-m", message)
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git merge: %w: %s", err, string(out))
	}
	return nil
}

func deleteBranchForCLI(ctx context.Context, repoPath, branchName string) error {
	cmd := exec.CommandContext(ctx, "git", "branch", "-D", branchName)
	cmd.Dir = repoPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git branch -D: %w: %s", err, string(out))
	}
	return nil
}
