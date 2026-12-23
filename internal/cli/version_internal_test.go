package cli

import (
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
)

func TestDevelVersionFromSettings(t *testing.T) {
	rev := "c23a3339b24535cbf66670829d499fe956fea3b7"
	cases := []struct {
		name     string
		settings []debug.BuildSetting
		want     string
	}{
		{"no vcs settings", nil, ""},
		{"revision only", []debug.BuildSetting{{Key: "vcs.revision", Value: rev}}, "devel-c23a3339b245"},
		{"dirty tree", []debug.BuildSetting{{Key: "vcs.revision", Value: rev}, {Key: "vcs.modified", Value: "true"}}, "devel-c23a3339b245-dirty"},
		{"clean tree", []debug.BuildSetting{{Key: "vcs.revision", Value: rev}, {Key: "vcs.modified", Value: "false"}}, "devel-c23a3339b245"},
		{"empty revision", []debug.BuildSetting{{Key: "vcs.modified", Value: "true"}}, ""},
	}
	for _, tc := range cases {
		if got := develVersionFromSettings(tc.settings); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestShouldAutoInstallCompletions(t *testing.T) {
	for _, tc := range []struct {
		name        string
		args        []string
		interactive bool
		want        bool
	}{
		{"interactive command", []string{"new"}, true, true},
		{"piped command", []string{"new"}, false, false},
		{"help", []string{"--help"}, true, false},
		{"version", []string{"version"}, true, false},
		{"hidden completion", []string{"__complete", "bash"}, true, false},
		{"script emission", []string{"completions", "bash"}, true, false},
		{"explicit install", []string{"completions", "install"}, true, false},
		{"no arguments", nil, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldAutoInstallCompletions(tc.args, tc.interactive); got != tc.want {
				t.Errorf("shouldAutoInstallCompletions(%v, %t) = %t, want %t", tc.args, tc.interactive, got, tc.want)
			}
		})
	}
}

func TestMainDoesNotInstallCompletionsForPipedHelpOrVersion(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "/bin/bash")
	originalArgs, originalStdout := os.Args, os.Stdout
	defer func() {
		os.Args = originalArgs
		os.Stdout = originalStdout
	}()

	for _, args := range [][]string{
		{"labyrinth", "--help"},
		{"labyrinth", "version"},
	} {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		os.Args = args
		os.Stdout = w
		if code := Main(); code != 0 {
			t.Errorf("%v: Main() = %d", args, code)
		}
		_ = w.Close()
		os.Stdout = originalStdout
		_, _ = io.Copy(io.Discard, r)
		_ = r.Close()

		for _, path := range []string{
			filepath.Join(home, ".bashrc"),
			filepath.Join(home, ".local/share/bash-completion/completions/labyrinth"),
		} {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("%v modified %s (stat err: %v)", args, path, err)
			}
		}
	}
}
