package cli

import (
	"bytes"
	"runtime/debug"
	"slices"
	"strings"
	"testing"

	_ "github.com/CeyhunBoran/pixopher/internal/golden" // registers -update
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

func run(t *testing.T, info BuildInfo, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = Execute(info, args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestVersionPrintsLdflagsValues(t *testing.T) {
	info := BuildInfo{Version: "v0.1.0", Commit: "abc1234", Date: "2026-11-23T10:00:00Z"}
	code, out, errOut := run(t, info, "version")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	want := "pixopher v0.1.0 (commit abc1234, built 2026-11-23T10:00:00Z)\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestVersionFlagMatchesCommand(t *testing.T) {
	info := BuildInfo{Version: "v0.1.0", Commit: "abc1234", Date: "2026-11-23T10:00:00Z"}
	_, want, _ := run(t, info, "version")
	code, out, errOut := run(t, info, "--version")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if out != want {
		t.Fatalf("--version printed %q, version printed %q", out, want)
	}
	if code, _, _ := run(t, info, "-v"); code != 1 {
		t.Fatalf("-v exit %d, want 1: it is not a flag", code)
	}
	if code, _, _ := run(t, info, "show", "--version"); code != 1 {
		t.Fatalf("show --version exit %d, want 1: only the root has it", code)
	}
}

func TestVersionRejectsArgs(t *testing.T) {
	code, _, errOut := run(t, BuildInfo{}, "version", "extra")
	if code != 1 {
		t.Fatalf("exit %d, want 1 (stderr %q)", code, errOut)
	}
}

func TestResolve(t *testing.T) {
	vcs := &debug.BuildInfo{
		Main: debug.Module{Version: "v0.1.1-0.20261123100000-abcdef123456"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "abcdef1234567890"},
			{Key: "vcs.time", Value: "2026-11-23T10:00:00Z"},
		},
	}
	devel := &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}
	tests := []struct {
		name string
		in   BuildInfo
		bi   *debug.BuildInfo
		want BuildInfo
	}{
		{
			name: "no build info",
			in:   BuildInfo{},
			want: BuildInfo{DefaultVersion, DefaultCommit, DefaultDate},
		},
		{
			name: "go install fills from build info",
			in:   BuildInfo{DefaultVersion, DefaultCommit, DefaultDate},
			bi:   vcs,
			want: BuildInfo{"v0.1.1-0.20261123100000-abcdef123456", "abcdef1234567890", "2026-11-23T10:00:00Z"},
		},
		{
			name: "ldflags win over build info",
			in:   BuildInfo{"v0.1.0", "1111111", "2026-01-01T00:00:00Z"},
			bi:   vcs,
			want: BuildInfo{"v0.1.0", "1111111", "2026-01-01T00:00:00Z"},
		},
		{
			name: "devel version stays dev",
			in:   BuildInfo{},
			bi:   devel,
			want: BuildInfo{DefaultVersion, DefaultCommit, DefaultDate},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.in.Resolve(func() (*debug.BuildInfo, bool) { return tt.bi, tt.bi != nil })
			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestCompletion checks that each script is registered for the name it was
// asked for and no other: a script for the wrong name completes nothing.
func TestCompletion(t *testing.T) {
	registers := map[string]string{
		"bash":       "__start_NAME NAME\n",
		"zsh":        "#compdef NAME\n",
		"fish":       "complete -c NAME ",
		"powershell": "-CommandName 'NAME'",
	}
	for shell, line := range registers {
		for _, name := range []string{"", "pixopher", "pxo", "my-pxo_2"} {
			t.Run(shell+"/"+name, func(t *testing.T) {
				args := []string{"completion", shell}
				want := "pixopher"
				if name != "" {
					args = append(args, "--name", name)
					want = name
				}
				code, out, errOut := run(t, BuildInfo{}, args...)
				if code != 0 || errOut != "" {
					t.Fatalf("exit %d, stderr %q", code, errOut)
				}
				if l := strings.ReplaceAll(line, "NAME", want); !strings.Contains(out, l) {
					t.Fatalf("script has no %q:\n%.600s", l, out)
				}
				if want != "pixopher" && strings.Contains(out, "pixopher") {
					t.Fatalf("script for %s mentions pixopher", want)
				}
				// Text also with --json: a shell reads it.
				if _, js, _ := run(t, BuildInfo{}, append(args, "--json")...); js != out {
					t.Fatal("--json changes the script")
				}
				if _, short, _ := run(t, BuildInfo{}, append(args, "--no-descriptions")...); short == out {
					t.Fatal("--no-descriptions changes nothing")
				}
			})
		}
	}
}

func TestCompletionRefuses(t *testing.T) {
	for _, args := range [][]string{
		{"bash", "--name", ""},
		{"bash", "--name", "a b"},
		{"zsh", "--name", "pxo;id"},
		{"fish", "--name", "$(id)"},
		{"bash", "--name", "-pxo"},
		{"bash", "--name", "pxo\nid"},
		{"bash", "pxo"},
		{"tcsh"},
	} {
		code, out, errOut := run(t, BuildInfo{}, append([]string{"completion"}, args...)...)
		if code != 1 || out != "" || !strings.Contains(errOut, "usage") {
			t.Errorf("completion %q: exit %d, stdout %.80q, stderr %q", args, code, out, errOut)
		}
	}
}

func TestUnknownCommandIsUsageError(t *testing.T) {
	code, _, errOut := run(t, BuildInfo{}, "nope")
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if !strings.Contains(errOut, "unknown command") {
		t.Fatalf("stderr %q does not mention the unknown command", errOut)
	}
}

// TestCompletionOfArguments asks for completions as the scripts do.
func TestCompletionOfArguments(t *testing.T) {
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	for _, l := range []string{"new a.pxo --size 8x8", "layer add hat", "region set brim 0,0 2,2"} {
		if s.sh(l) != 0 {
			t.Fatal(s.out.String())
		}
	}
	for _, tt := range []struct {
		line      []string
		want, not string
	}{
		{[]string{"rect", "--"}, "--outline", "--quality"},
		{[]string{"rect", "--layer", "hat", "--"}, "--mask", "hat"},
		{[]string{"rect", "--layer", ""}, "hat", "--mask"},
		{[]string{"rect", "a.pxo", "-l", ""}, "", "--mask"},
		{[]string{"rect", "--mask", ""}, "%brim", "ink"},
		{[]string{"rect", "--mask="}, "--mask=%brim", ""},
		{[]string{"rect", "a.pxo", "0,0", "2,2", ""}, "ink", "--mask"},
		{[]string{"rect", "%brim", ""}, "ink", ""},
		{[]string{"rect", "0,0,2,2", ""}, "ink", ""},
		{[]string{"shade", "--style", ""}, "rim", "hat"},
		{[]string{"layer", "blend", "a.pxo", "hat", ""}, "multiply", "hat"},
		{[]string{"export", "--"}, "--atlas-format", "--mask"},
		{[]string{"export", "--atlas-format", ""}, "aseprite", ""},
		{[]string{"undo", "--"}, "--as", ""},
		{[]string{"log", "--"}, "--limit", ""},
		{[]string{"lint", "--"}, "--fail-on", ""},
		{[]string{"lint", "f"}, "fix", ""},
		{[]string{"serve", "--"}, "--help", ""},
		{[]string{"rect", "nope.pxo", "--mask", ""}, "", "%brim"},
	} {
		var out, errOut bytes.Buffer
		cfg := testConfig(nil)
		cfg.ops = ops.Default
		execute(BuildInfo{}, cfg, append([]string{"__completeNoDesc"}, tt.line...), &out, &errOut)
		lines := strings.Split(out.String(), "\n")
		if tt.want != "" && !slices.Contains(lines, tt.want) || tt.not != "" && slices.Contains(lines, tt.not) {
			t.Errorf("%q: want %q and not %q in %q (%s)", tt.line, tt.want, tt.not, lines, errOut.String())
		}
	}
}
