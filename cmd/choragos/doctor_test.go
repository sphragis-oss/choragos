// SPDX-License-Identifier: Apache-2.0

package main

import (
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sphragis-oss/choragos/internal/config"
	"github.com/sphragis-oss/choragos/internal/deck"
)

func TestDoctorWorktreeChecks(t *testing.T) {
	t.Chdir(t.TempDir())
	f := "c.toml"
	body := `[[roles]]
name = "orchestrator"
command = "cat"
start = true

[[roles]]
name = "coder"
command = "cat"
worktree = true
`
	if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	runDoctor(&out, f)
	if !strings.Contains(out.String(), "worktree:coder") || !strings.Contains(out.String(), "not a git repository") {
		t.Fatalf("outside a repo the worktree check must FAIL:\n%s", out.String())
	}
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "t@example.com"}, {"config", "user.name", "t"}, {"-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "one"}} {
		if o, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, o)
		}
	}
	out.Reset()
	runDoctor(&out, f)
	if !strings.Contains(out.String(), "worktree:coder") || !strings.Contains(out.String(), "will create") {
		t.Fatalf("in a repo the worktree check must report the plan:\n%s", out.String())
	}
}

func TestWorktreeCheckNoGit(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if level, msg := worktreeCheck(config.Role{Name: "c"}); level != "FAIL" || !strings.Contains(msg, "PATH") {
		t.Fatalf("no git must FAIL: %s %s", level, msg)
	}
}

func TestWorktreeCheckEmptyRepoAndReuse(t *testing.T) {
	t.Chdir(t.TempDir())
	r := config.Role{Name: "coder"}
	git := func(args ...string) {
		if o, err := exec.Command("git", append([]string{"-c", "commit.gpgsign=false"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, o)
		}
	}
	git("init", "-q")
	if level, msg := worktreeCheck(r); level != "FAIL" || !strings.Contains(msg, "no commits") {
		t.Fatalf("empty repo must FAIL: %s %s", level, msg)
	}
	git("config", "user.email", "t@example.com")
	git("config", "user.name", "t")
	git("commit", "-q", "--allow-empty", "-m", "one")
	git("branch", deck.WorktreeBranch(r.Name))
	if level, msg := worktreeCheck(r); level != "OK" || !strings.Contains(msg, "will reuse") {
		t.Fatalf("existing branch must report reuse: %s %s", level, msg)
	}
}

func TestDoctorWarnsOnSameVendorJudge(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "c.toml")
	body := `[[roles]]
name = "orchestrator"
command = "cat"
start = true

[[roles]]
name = "coder"
command = "cat"
judge = "reviewer"

[[roles]]
name = "reviewer"
command = "cat"
`
	if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	runDoctor(&out, f) // overall failures depend on the environment (TERM, PATH); only the WARN matters here
	if !strings.Contains(out.String(), "judge:coder") || !strings.Contains(out.String(), "self-agree") {
		t.Fatalf("same-vendor judge WARN missing:\n%s", out.String())
	}
}

func TestDoctorWarnsOnModelForUnknownCLI(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "c.toml")
	body := `[[roles]]
name = "coder"
command = "cat"
model = "opus"
start = true
`
	if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	runDoctor(&out, f)
	if !strings.Contains(out.String(), "not a known model-aware CLI") {
		t.Fatalf("model_flag WARN missing:\n%s", out.String())
	}
}

func TestDoctorQuietOnModelFlagOptOut(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "c.toml")
	body := `[[roles]]
name = "orchestrator"
command = "claude"
model = "opus"
start = true

[[roles]]
name = "coder"
command = "cat"
model = "opus"
model_flag = ""
`
	if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	runDoctor(&out, f)
	if strings.Contains(out.String(), "model-aware") {
		t.Fatalf("unexpected model_flag WARN for known CLI or explicit opt-out:\n%s", out.String())
	}
}

func TestDoctorQuietOnCrossVendorJudge(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "c.toml")
	body := `[[roles]]
name = "coder"
command = "cat"
start = true
judge = "reviewer"

[[roles]]
name = "reviewer"
command = "sh"
`
	if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	runDoctor(&out, f)
	if strings.Contains(out.String(), "judge:") {
		t.Fatalf("unexpected judge WARN for cross-vendor pair:\n%s", out.String())
	}
}

func TestDoctorWarnsOnNonOwnerPromptReference(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "c.toml")
	body := `[[roles]]
name = "orchestrator"
command = "cat"
start = true

[[roles]]
name = "dev"
command = "cat"
prompt_template = "Fix bugs and update defects.md when done."

[[roles]]
name = "qa"
command = "cat"
owns_files = ["defects.md"]
prompt_template = "Verify fixes; only you edit defects.md."
`
	if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	runDoctor(&out, f)
	if !strings.Contains(out.String(), "ownership:dev") {
		t.Fatalf("non-owner write instruction WARN missing:\n%s", out.String())
	}
	if strings.Contains(out.String(), "ownership:qa") {
		t.Fatalf("owner wrongly warned:\n%s", out.String())
	}
}

func TestDoctorQuietOnReadOnlyReferences(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "c.toml")
	body := `[[roles]]
name = "orchestrator"
command = "cat"
start = true
prompt_template = "Done only when defects.md lists no open defects."

[[roles]]
name = "dev"
command = "cat"
prompt_template = "Consult defects.md for open bugs. Never edit defects.md; do not modify defects.md either."

[[roles]]
name = "qa"
command = "cat"
owns_files = ["defects.md"]
`
	if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	runDoctor(&out, f)
	if strings.Contains(out.String(), "ownership:") {
		t.Fatalf("read or negated references wrongly warned:\n%s", out.String())
	}
}

func TestDoctorQuietOnDefectsFlowTemplate(t *testing.T) {
	body, err := templatesFS.ReadFile("templates/defects-flow.toml")
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "c.toml")
	if err := os.WriteFile(f, body, 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	runDoctor(&out, f)
	if strings.Contains(out.String(), "ownership:") {
		t.Fatalf("shipped template trips its own ownership WARN:\n%s", out.String())
	}
}

func TestDoctorMetricsLines(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "c.toml")
	write := func(listen string) {
		t.Helper()
		body := "[[roles]]\nname = \"coder\"\ncommand = \"cat\"\nstart = true\n"
		if listen != "" {
			body += "\n[metrics]\nlisten = \"" + listen + "\"\n"
		}
		if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := func() string {
		var out strings.Builder
		runDoctor(&out, f)
		return out.String()
	}
	write("")
	if out := run(); !strings.Contains(out, "OK    metrics        off") {
		t.Fatalf("no [metrics] must report off:\n%s", out)
	}
	write("127.0.0.1:0")
	if out := run(); !strings.Contains(out, "127.0.0.1:0 bindable") || strings.Contains(out, "non-loopback") {
		t.Fatalf("loopback listen must be OK without the exposure WARN:\n%s", out)
	}
	write("0.0.0.0:0")
	if out := run(); !strings.Contains(out, "non-loopback address exposes the endpoint") {
		t.Fatalf("non-loopback listen must WARN:\n%s", out)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	write(ln.Addr().String())
	if out := run(); !strings.Contains(out, "cannot listen on "+ln.Addr().String()) {
		t.Fatalf("a taken port must WARN:\n%s", out)
	}
}

func TestClaudeVerbAllowed(t *testing.T) {
	for _, c := range []struct {
		args []string
		want bool
	}{
		{nil, false},
		{[]string{"--strict-mcp-config"}, false},
		{[]string{"--permission-mode", "acceptEdits"}, false},
		{[]string{"--allowedTools", "Bash(go *)", "Bash(choragos delegate *)"}, false},
		{[]string{"--allowedTools", "Bash(choragos work-done *)"}, true},
		{[]string{"--allowedTools", "Bash(choragos work-done:*)"}, true},
		{[]string{"--allowedTools=Read,Bash(choragos work-done *)"}, true},
		{[]string{"--allowedTools", "Bash(choragos *)"}, true},
		{[]string{"--allowedTools", "Bash"}, true},
		{[]string{"--dangerously-skip-permissions"}, true},
		{[]string{"--permission-mode", "bypassPermissions"}, true},
		{[]string{"--permission-mode=bypassPermissions"}, true},
	} {
		if got := claudeVerbAllowed(c.args, "work-done"); got != c.want {
			t.Errorf("claudeVerbAllowed(%q) = %v, want %v", c.args, got, c.want)
		}
	}
}

func TestDoctorClaudePermissionWarn(t *testing.T) {
	f := filepath.Join(t.TempDir(), "c.toml")
	body := `[[roles]]
name = "orchestrator"
command = "claude"
start = true

[[roles]]
name = "coder"
command = "/usr/local/bin/claude"
args = ["--strict-mcp-config"]

[[roles]]
name = "reviewer"
command = "claude"
args = ["--allowedTools", "Bash(choragos work-done *)"]

[[roles]]
name = "other"
command = "cat"
`
	if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	runDoctor(&out, f)
	for _, want := range []string{
		`permission:orchestrator claude will stop at a permission prompt on "choragos delegate"`,
		`permission:coder claude will stop at a permission prompt on "choragos work-done"`,
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q:\n%s", want, out.String())
		}
	}
	for _, quiet := range []string{"permission:reviewer", "permission:other"} {
		if strings.Contains(out.String(), quiet) {
			t.Errorf("%s must not warn:\n%s", quiet, out.String())
		}
	}
}

func TestDoctorQuietOnShippedClaudeRoles(t *testing.T) {
	var files []string
	for _, pat := range []string{"templates/*.toml", "templates/auto/*.toml"} {
		m, err := fs.Glob(templatesFS, pat)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, m...)
	}
	if len(files) < 10 {
		t.Fatalf("expected the shipped templates, got %v", files)
	}
	for _, name := range files {
		body, err := templatesFS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(t.TempDir(), "c.toml")
		if err := os.WriteFile(f, body, 0o600); err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		runDoctor(&out, f)
		if strings.Contains(out.String(), "permission:") {
			t.Errorf("%s trips the claude permission WARN:\n%s", name, out.String())
		}
	}
}

func TestDoctorClaudeJudgeVerdictWarn(t *testing.T) {
	f := filepath.Join(t.TempDir(), "c.toml")
	write := func(judgeArgs string) string {
		t.Helper()
		body := `[[roles]]
name = "lead"
command = "cat"
start = true

[[roles]]
name = "coder"
command = "cat"
judge = "reviewer"

[[roles]]
name = "tester"
command = "cat"
judge = "reviewer"

[[roles]]
name = "reviewer"
command = "claude"
args = [` + judgeArgs + `]
`
		if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		runDoctor(&out, f)
		return out.String()
	}
	const warn = "permission:reviewer claude will stop at a permission prompt writing its verdict"
	if out := write(`"--allowedTools", "Bash(choragos work-done *)"`); strings.Count(out, warn) != 1 {
		t.Fatalf("a claude judge that cannot write its verdict must WARN once:\n%s", out)
	}
	for _, args := range []string{
		`"--allowedTools", "Bash(choragos work-done *)", "Edit(/.choragos/judge-verdict-*)"`,
		`"--permission-mode", "acceptEdits", "--allowedTools", "Bash(choragos work-done *)"`,
		`"--permission-mode", "bypassPermissions"`,
		`"--dangerously-skip-permissions"`,
	} {
		if out := write(args); strings.Contains(out, "permission:reviewer") {
			t.Errorf("args [%s] must not warn:\n%s", args, out)
		}
	}
}
