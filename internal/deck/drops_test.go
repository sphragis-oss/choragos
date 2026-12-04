// SPDX-License-Identifier: Apache-2.0

package deck

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sphragis-oss/choragos/internal/config"
	"github.com/sphragis-oss/choragos/internal/ipc"
	"github.com/sphragis-oss/choragos/internal/pane"
)

func TestDispatchRefusalsReachTheSender(t *testing.T) {
	m := newTestModel(startCatPanes(t, "orchestrator", "coder"))
	err := m.dispatch(ipc.Command{Cmd: "delegate", To: []string{"coder", "ghost"}, Task: "x"})
	if err == nil || !strings.Contains(err.Error(), "ghost") || strings.Contains(err.Error(), "coder") {
		t.Fatalf("unknown target must be refused by name, the live one delivered: %v", err)
	}
	if len(m.board) != 1 || m.board[0].to != "coder" {
		t.Fatalf("live target must still get its task: %+v", m.board)
	}
	m.panes[1].exited = true
	if err := m.dispatch(ipc.Command{Cmd: "delegate", To: []string{"coder"}, Task: "x"}); err == nil {
		t.Fatal("delegate to an exited role must be refused")
	}
	m.panes[0].exited = true
	if err := m.dispatch(ipc.Command{Cmd: "work-done", Task: "x"}); err == nil {
		t.Fatal("work-done with no orchestrator must be refused, not dropped")
	}
}

func TestDispatchRefusesWhenGatewayDown(t *testing.T) {
	m := newTestModel(startCatPanes(t, "orchestrator", "coder"))
	m.sphragisOn = true
	for _, c := range []string{"delegate", "work-done"} {
		if err := m.dispatch(ipc.Command{Cmd: c, To: []string{"coder"}, Task: "x"}); err == nil || !strings.Contains(err.Error(), "gateway") {
			t.Fatalf("%s with the gateway down must be refused with the reason: %v", c, err)
		}
	}
}

func TestHandleIPCReturnsTheLoopVerdict(t *testing.T) {
	m := newTestModel(startCatPanes(t, "orchestrator", "coder"))
	m.notify = func(v any) {
		msg := v.(ipcMsg)
		go msg.answer(m.dispatch(msg.cmd))
	}
	if err := m.handleIPC(ipc.Command{Cmd: "delegate", To: []string{"ghost"}, Task: "x"}); err == nil {
		t.Fatal("the socket handler must return the dispatch refusal")
	}
	if err := m.handleIPC(ipc.Command{Cmd: "ping"}); err != nil {
		t.Fatalf("ping must ack ok: %v", err)
	}
}

func TestSenderTokensScopeTheVerbs(t *testing.T) {
	m := newTestModel(startCatPanes(t, "orchestrator", "coder", "reviewer"))
	orc, coder, reviewer := roleToken("orchestrator"), roleToken("coder"), roleToken("reviewer")
	if err := m.dispatch(ipc.Command{Cmd: "delegate", To: []string{"reviewer"}, Task: "x", Token: coder}); err == nil {
		t.Fatal("a worker must not delegate")
	}
	if err := m.dispatch(ipc.Command{Cmd: "delegate", To: []string{"coder"}, Task: "x", Token: orc}); err != nil {
		t.Fatalf("the orchestrator delegates: %v", err)
	}
	if err := m.dispatch(ipc.Command{Cmd: "work-done", ID: "T1", Task: "done", Token: reviewer}); err == nil {
		t.Fatal("a role must not close another role's task")
	}
	if !m.board[0].doneAt.IsZero() {
		t.Fatal("the refused work-done must leave the task open")
	}
	if err := m.dispatch(ipc.Command{Cmd: "work-done", ID: "T1", Task: "done", Token: "stale"}); err == nil {
		t.Fatal("an unknown token must be refused")
	}
	if err := m.dispatch(ipc.Command{Cmd: "work-done", ID: "T1", Task: "done", Token: coder}); err != nil {
		t.Fatalf("the owner reports its task: %v", err)
	}
	if m.board[0].doneAt.IsZero() {
		t.Fatal("the owner's work-done must resolve the task")
	}
	// no token is the operator at a shell, as before
	if err := m.dispatch(ipc.Command{Cmd: "delegate", To: []string{"coder"}, Task: "x"}); err != nil {
		t.Fatalf("the operator delegates without a token: %v", err)
	}
}

func TestRoleEnvCarriesItsToken(t *testing.T) {
	env := roleEnv(config.Role{Name: "coder"}, "/tmp/s.sock", "")
	want := ipc.EnvToken + "=" + roleToken("coder")
	found := false
	for _, kv := range env {
		found = found || kv == want
	}
	if !found || roleToken("coder") == roleToken("reviewer") {
		t.Fatalf("role env must carry a per-role token: %v", env)
	}
}

func TestGatedDelegationKeepsNoToken(t *testing.T) {
	m := newTestModel(startCatPanes(t, "orchestrator", "coder"))
	m.panes[1].role.Approve = true
	if err := m.dispatch(ipc.Command{Cmd: "delegate", To: []string{"coder"}, Task: "x", Token: roleToken("orchestrator")}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(contextDir, snapshotName))
	if err != nil || len(m.gates) != 1 || m.gates[0].cmd.Token != "" || strings.Contains(string(b), "token") {
		t.Fatalf("the snapshot must not persist sender tokens: %v %s", err, b)
	}
}

func TestLostTasksAreClosedAndReported(t *testing.T) {
	m := newTestModel(startCatPanes(t, "orchestrator", "coder"))
	m.dispatch(ipc.Command{Cmd: "delegate", To: []string{"coder"}, Task: "x"})
	m.panes[1].exited = true
	m.autoRestart(m.panes[1], 1)
	if ev := m.board[0]; ev.doneAt.IsZero() || !ev.lost {
		t.Fatalf("an exited worker's open task must close as lost: %+v", ev)
	}
	if m.tasksInFlight("coder") {
		t.Fatal("a lost task must not block later reloads")
	}
	if !waitFor(func() bool { return strings.Contains(m.panes[0].pane.Render(), "Task T1 delegated to coder") }) {
		t.Fatalf("orchestrator never heard about the lost task:\n%q", m.panes[0].pane.Render())
	}
	if w := toWireTasks(m.board); !w[0].Lost || !fromWireTasks(w)[0].lost {
		t.Fatalf("lost must survive the wire and the snapshot: %+v", w)
	}
}

func TestLostJudgeRoundGatesAHuman(t *testing.T) {
	m := newTestModel(startCatPanes(t, "orchestrator", "coder", "reviewer"))
	m.panes[1].role.Judge = "reviewer"
	loop := &judgeLoop{origID: "T1", builder: "coder", round: 1, phase: "judge"}
	m.loops = map[string]*judgeLoop{"T2": loop}
	m.recordTask(taskEvent{at: time.Now(), kind: "delegate", id: "T2", to: "reviewer"})
	m.restart(m.panes[2], 2, 40, 6)
	if len(m.gates) != 1 || m.gates[0].reason != "judge exited" || len(m.loops) != 0 {
		t.Fatalf("a restarted judge must fail its loop closed once: gates=%+v loops=%v", m.gates, m.loops)
	}
}

func TestInjectWaitsForPromptAndSpacesLines(t *testing.T) {
	m := newTestModel(startCatPanes(t, "orchestrator", "coder"))
	orc := m.panes[0]
	_ = orc.pane.Input([]byte("Do you want to proceed? (y/n)\r"))
	if !waitFor(func() bool { return needsInput(orc) }) {
		t.Fatal("orchestrator never showed the prompt")
	}
	m.inject(orc, "first-line")
	m.inject(orc, "second-line")
	time.Sleep(2 * injectGap)
	m.drainInjects()
	if len(orc.injectQ) != 2 || strings.Contains(orc.pane.Render(), "first-line") {
		t.Fatalf("lines must hold while a prompt shows: q=%v\n%q", orc.injectQ, orc.pane.Render())
	}
	// the user answers; the prompt scrolls out of the watched tail
	_ = orc.pane.Input([]byte(strings.Repeat("y\r", 16)))
	if !waitFor(func() bool { return !needsInput(orc) }) {
		t.Fatal("prompt never cleared")
	}
	m.drainInjects()
	m.drainInjects()
	if len(orc.injectQ) != 1 {
		t.Fatalf("one line per gap, so their Enters cannot merge: q=%v", orc.injectQ)
	}
	if !waitFor(func() bool { m.drainInjects(); return len(orc.injectQ) == 0 }) {
		t.Fatal("queue never drained")
	}
}

func TestDelegationBehindAPromptReachesOrchestrator(t *testing.T) {
	m := newTestModel(startCatPanes(t, "orchestrator", "coder"))
	coder := m.panes[1]
	_ = coder.pane.Input([]byte("Do you want to proceed? (y/n)\r"))
	if !waitFor(func() bool { return needsInput(coder) }) {
		t.Fatal("coder never showed the prompt")
	}
	m.checkWaiting() // the prompt is already known before any task exists
	if err := m.dispatch(ipc.Command{Cmd: "delegate", To: []string{"coder"}, Task: "x"}); err != nil {
		t.Fatal(err)
	}
	if len(coder.injectQ) != 1 {
		t.Fatalf("the task line must hold behind the prompt: %v", coder.injectQ)
	}
	if !waitFor(func() bool { return strings.Contains(m.panes[0].pane.Render(), "during task T1") }) {
		t.Fatalf("orchestrator never heard the task is blocked:\n%q", m.panes[0].pane.Render())
	}
}

func TestBootWaitsForStartupPrompt(t *testing.T) {
	m := newTestModel(startCatPanes(t, "orchestrator"))
	orc := m.panes[0]
	_ = orc.pane.Input([]byte("Enter to confirm - Esc to cancel\r"))
	if !waitFor(func() bool { return needsInput(orc) }) {
		t.Fatal("pane never showed the startup prompt")
	}
	orc.startedAt, orc.lastActive = time.Now().Add(-time.Minute), time.Now().Add(-time.Minute)
	orc.booted = false
	m.bootPanes()
	if orc.booted {
		t.Fatal("boot must not type into a startup prompt")
	}
	_ = orc.pane.Input([]byte(strings.Repeat("y\r", 16)))
	if !waitFor(func() bool { return !needsInput(orc) }) {
		t.Fatal("prompt never cleared")
	}
	orc.lastActive = time.Now().Add(-time.Minute)
	m.bootPanes()
	if !orc.booted {
		t.Fatal("boot must proceed once the prompt is answered")
	}
}

func TestTimeoutShowsOnAttachAndRearmsOnResume(t *testing.T) {
	w := toWireTasks([]taskEvent{{kind: "delegate", id: "T1", to: "coder", timedOut: true}})
	if !fromWireTasks(w)[0].timedOut {
		t.Fatal("an attached client must see the timeout flag")
	}
	m := newTestModel(nil)
	m.applyResume(&Snapshot{Board: w})
	if m.board[0].timedOut {
		t.Fatal("resume must re-arm the timeout: it is the backstop for a worker the quit took")
	}
}

func TestResumeCreditsDowntimeAndRestartsExpiredClocks(t *testing.T) {
	now := time.Now()
	w := toWireTasks([]taskEvent{
		{kind: "delegate", id: "T1", to: "coder", at: now.Add(-2 * time.Hour)},
		{kind: "delegate", id: "T2", to: "coder", at: now.Add(-2 * time.Hour), timedOut: true},
	})
	m := newTestModel(nil)
	m.applyResume(&Snapshot{Board: w, Saved: now.Add(-time.Hour)})
	if ran := time.Since(m.board[0].at).Round(time.Minute); ran != time.Hour {
		t.Fatalf("the hour the deck was down must not count: ran=%s", ran)
	}
	if ran := time.Since(m.board[1].at); m.board[1].timedOut || ran > time.Minute {
		t.Fatalf("an expired task must get a full window, not fire at once: timedOut=%v ran=%s", m.board[1].timedOut, ran)
	}
}

func TestInjectWaitsForBootThenKeepsItsGap(t *testing.T) {
	m := newTestModel(startCatPanes(t, "orchestrator"))
	orc := m.panes[0]
	orc.booted = false
	orc.startedAt, orc.lastActive = time.Now().Add(-time.Minute), time.Now().Add(-time.Minute)
	m.inject(orc, "QUEUED-LINE")
	m.drainInjects()
	if len(orc.injectQ) != 1 {
		t.Fatal("a line must wait for boot: the agent is not reading yet")
	}
	m.bootPanes()
	m.drainInjects()
	if !orc.booted || len(orc.injectQ) != 1 {
		t.Fatalf("the queued line must not ride the boot line's Enter: booted=%v q=%v", orc.booted, orc.injectQ)
	}
	if !waitFor(func() bool { m.drainInjects(); return strings.Contains(orc.pane.Render(), "QUEUED-LINE") }) {
		t.Fatalf("queued line never followed the boot:\n%q", orc.pane.Render())
	}
}

func TestNudgeResendsEnterOnlyToASilentPane(t *testing.T) {
	got := &capture{}
	e := &entry{role: config.Role{Name: "coder"}, booted: true, pane: pane.Remote(80, 24, got.add, func(int, int) {})}
	var buf strings.Builder
	s := &session{panes: []*entry{e}, events: slog.New(slog.NewTextHandler(&buf, nil))}
	injectLine(e, "TASK")
	if !waitFor(func() bool { return got.text() == "TASK\r" }) {
		t.Fatalf("line and its Enter never arrived: %q", got.text())
	}
	sent := time.Now().Add(-2 * bootVerifyAfter)
	e.lastInject, e.lastActive = sent, sent.Add(2*submitQuiet)
	s.nudge(e)
	if got.text() != "TASK\r" {
		t.Fatalf("an agent that kept drawing took the line: %q", got.text())
	}
	e.nudged, e.lastActive = false, sent
	s.nudge(e)
	s.nudge(e)
	if got.text() != "TASK\r\r" || !strings.Contains(buf.String(), "line not submitted") {
		t.Fatalf("a silent pane gets exactly one more Enter: %q log=%q", got.text(), buf.String())
	}
}

func TestReportSpansARotationMidRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.log")
	old := `time=2026-07-13T13:00:00Z level=INFO msg="deck starting" dir=/old` + "\n" +
		`time=2026-07-13T13:10:00Z level=INFO msg="deck starting" dir=/run` + "\n" +
		`time=2026-07-13T13:10:05Z level=INFO msg=delegate id=T1 from=orchestrator to=coder task=x` + "\n"
	cur := `time=2026-07-13T13:11:05Z level=INFO msg=work-done id=T1 to=orchestrator done=false task=x` + "\n"
	if err := os.WriteFile(path+".1", []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(cur), 0o600); err != nil {
		t.Fatal(err)
	}
	log, err := readEventLog(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log, "dir=/run") || !strings.Contains(log, "msg=delegate") || strings.Contains(log, "dir=/old") {
		t.Fatalf("the report must cover the whole last run and nothing before it:\n%s", log)
	}
	data, err := aggregateReport(log, path)
	if err != nil || data.rows["coder"] == nil || data.rows["coder"].tasks != 1 {
		t.Fatalf("the task delegated before the rotation must be counted: %v %+v", err, data.rows["coder"])
	}
}

func TestBoardCapKeepsOpenDelegations(t *testing.T) {
	m := newTestModel(nil)
	m.recordTask(taskEvent{kind: "delegate", id: "T1", to: "coder"})
	for range boardCap + 50 {
		m.recordTask(taskEvent{kind: "work-done", id: "other"})
	}
	if len(m.board) != boardCap || m.board[0].id != "T1" {
		t.Fatalf("an open delegation must outlive the cap: len=%d first=%+v", len(m.board), m.board[0])
	}
	m.resolveTask("T1")
	m.recordTask(taskEvent{kind: "work-done", id: "other"})
	if m.board[0].id == "T1" {
		t.Fatal("a resolved delegation is evictable again")
	}
}

func TestCapFileRotatesWhileRunning(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.log")
	c, err := openCapFile(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"12345678", "abcdefgh", "ZZ"} {
		if _, err := c.Write([]byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	_ = c.Close()
	old, _ := os.ReadFile(path + ".1")
	cur, _ := os.ReadFile(path)
	if string(old) != "12345678" || string(cur) != "abcdefghZZ" {
		t.Fatalf("rotation must move whole writes: .1=%q current=%q", old, cur)
	}
}
