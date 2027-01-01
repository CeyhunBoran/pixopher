package cli

import (
	"bytes"
	"os/exec"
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
	if code, out, _ := run(t, info, "-v"); code != 0 || out != want {
		t.Fatalf("-v exit %d, printed %q", code, out)
	}
	for _, f := range []string{"--version", "-v"} {
		if code, _, _ := run(t, info, "show", f); code != 1 {
			t.Fatalf("show %s exit %d, want 1: only the root has it", f, code)
		}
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

// TestBuildString checks that the version line leaves out what isn't known.
func TestBuildString(t *testing.T) {
	for _, tt := range []struct {
		in   BuildInfo
		want string
	}{
		{BuildInfo{"v0.8.0", DefaultCommit, DefaultDate}, "pixopher v0.8.0"},
		{BuildInfo{"v0.8.0", "abc", DefaultDate}, "pixopher v0.8.0 (commit abc)"},
		{BuildInfo{"v0.8.0", DefaultCommit, "2026-01-01"}, "pixopher v0.8.0 (built 2026-01-01)"},
		{BuildInfo{"v0.8.0", "abc", "2026-01-01"}, "pixopher v0.8.0 (commit abc, built 2026-01-01)"},
	} {
		if got := tt.in.String(); got != tt.want {
			t.Errorf("%+v is %q, want %q", tt.in, got, tt.want)
		}
	}
}

// TestOtherInstall checks when version warns about the program's other name.
func TestOtherInstall(t *testing.T) {
	info := func(path, version string) *debug.BuildInfo {
		return &debug.BuildInfo{Main: debug.Module{Path: path, Version: version}}
	}
	for _, tt := range []struct {
		name, exe, self string
		other           *debug.BuildInfo // nil: not on PATH
		want            string
	}{
		{"older", "/bin/pxo", "v0.8.0", info(module, "v0.6.0"), "pixopher (/x/pixopher) is v0.6.0, but this pxo is v0.8.0; update both together"},
		{"windows name", "Pixopher.EXE", "v0.6.0", info(module, "v0.8.0"), "pxo (/x/pxo) is v0.8.0, but this pixopher is v0.6.0; update both together"},
		{"same", "pxo", "v0.8.0", info(module, "v0.8.0"), ""},
		{"not installed", "pxo", "v0.8.0", nil, ""},
		{"another program", "pxo", "v0.8.0", info("example.com/pixopher", "v1.0.0"), ""},
		{"other unknown", "pxo", "v0.8.0", info(module, "(devel)"), ""},
		{"self unknown", "pxo", "(devel)", info(module, "v0.8.0"), ""},
		{"own name", "my-pxo", "v0.8.0", info(module, "v0.6.0"), ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := otherInstall(tt.exe,
				func() (*debug.BuildInfo, bool) { return info(module, tt.self), true },
				func(n string) (string, error) {
					if tt.other == nil {
						return "", exec.ErrNotFound
					}
					return "/x/" + n, nil
				},
				func(string) (*debug.BuildInfo, error) { return tt.other, nil })
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
	for _, args := range [][]string{{"version"}, {"version", "--json"}} {
		var out, errOut strings.Builder
		cfg := defaultConfig()
		cfg.otherInstall = func() string { return "pxo is old" }
		if code := execute(BuildInfo{Version: "v1"}, cfg, args, &out, &errOut); code != 0 {
			t.Fatalf("exit %d: %s", code, &errOut)
		}
		if len(args) == 1 && errOut.String() != "warning: pxo is old\n" ||
			len(args) == 2 && (errOut.Len() > 0 || !strings.Contains(out.String(), `"warnings":["pxo is old"]`)) {
			t.Errorf("%v: stdout %q, stderr %q", args, &out, &errOut)
		}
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
