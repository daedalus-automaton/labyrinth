package cli

import (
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
