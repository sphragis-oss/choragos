// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/sphragis-oss/choragos/internal/checkpoint"
	"github.com/sphragis-oss/choragos/internal/config"
	"github.com/sphragis-oss/choragos/internal/deck"
	"github.com/sphragis-oss/choragos/internal/ipc"
	"github.com/sphragis-oss/choragos/internal/sphragis"
)

// maxSocketPath is a portable bound for sun_path (104 on darwin, 108 on linux).
const maxSocketPath = 100

// ownershipWriteVerbs mark a sentence as a write instruction; heuristic, WARN-grade only.
var ownershipWriteVerbs = []string{"write", "edit", "update", "modify", "close", "mark", "append", "record", "create", "delete", "maintain"}

// ownershipNegations clear a sentence that forbids the write instead of asking for it.
var ownershipNegations = []string{"never", "do not", "don't", "read-only", "read only"}

// ownershipWriteHint reports whether the prompt names the file next to an unnegated write verb.
func ownershipWriteHint(prompt, base string) bool {
	for _, seg := range strings.FieldsFunc(strings.ReplaceAll(prompt, ". ", ";"), func(r rune) bool { return r == ';' || r == '\n' }) {
		if !strings.Contains(seg, base) {
			continue
		}
		l := strings.ToLower(seg)
		negated := false
		for _, n := range ownershipNegations {
			if strings.Contains(l, n) {
				negated = true
				break
			}
		}
		if negated {
			continue
		}
		for _, v := range ownershipWriteVerbs {
			if strings.Contains(l, v) {
				return true
			}
		}
	}
	return false
}

// modelAwareCLI lists agent CLIs known to accept --model.
var modelAwareCLI = map[string]bool{"claude": true, "agy": true, "codex": true}

// claudeVerbAllowed reports whether args let claude run a protocol verb unprompted; heuristic, WARN-grade only.
func claudeVerbAllowed(args []string, verb string) bool {
	// shortcut: reads args only, not allow rules in claude settings files; read those if false WARNs get reported
	for i, a := range args {
		if a == "Bash" || a == "--dangerously-skip-permissions" || a == "--permission-mode=bypassPermissions" {
			return true
		}
		if a == "bypassPermissions" && i > 0 && args[i-1] == "--permission-mode" {
			return true
		}
		for _, p := range []string{"Bash(choragos " + verb, "Bash(choragos *)", "Bash(choragos:*)", "Bash(*)"} {
			if strings.Contains(a, p) {
				return true
			}
		}
	}
	return false
}

// claudeVerdictAllowed reports whether args let a claude judge write its verdict file unprompted; heuristic, WARN-grade only.
func claudeVerdictAllowed(args []string) bool {
	s := strings.Join(args, " ")
	for _, p := range []string{"judge-verdict", "acceptEdits", "bypassPermissions", "--dangerously-skip-permissions"} {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

// worktreeCheck reports whether a worktree role can get its isolation here.
func worktreeCheck(r config.Role) (level, msg string) {
	if _, err := exec.LookPath("git"); err != nil {
		return "FAIL", "worktree = true but git is not in PATH"
	}
	if err := exec.Command("git", "rev-parse", "--is-inside-work-tree").Run(); err != nil {
		return "FAIL", "worktree = true but this directory is not a git repository"
	}
	if err := exec.Command("git", "rev-parse", "HEAD").Run(); err != nil {
		return "FAIL", "worktree = true but the repository has no commits"
	}
	b := deck.WorktreeBranch(r.Name)
	if err := exec.Command("git", "rev-parse", "--verify", "refs/heads/"+b).Run(); err != nil {
		return "OK", fmt.Sprintf("will create %s on branch %s", deck.WorktreePath(r.Name), b)
	}
	return "OK", fmt.Sprintf("will reuse branch %s at %s", b, deck.WorktreePath(r.Name))
}

func doctorCmd() *cobra.Command {
	var cfgPath, bundle string
	var transcripts bool
	cmd := &cobra.Command{
		Use:     "doctor",
		Short:   "Check the environment for common problems before serving",
		GroupID: groupDeck,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			var buf bytes.Buffer
			if bundle != "" {
				out = io.MultiWriter(out, &buf)
			}
			fails := runDoctor(out, cfgPath)
			if bundle != "" {
				path := bundlePath(bundle)
				if err := writeBundle(path, cfgPath, buf.Bytes(), transcripts); err != nil {
					return err
				}
				cmd.Printf("debug bundle written to %s\n", path)
				if !transcripts {
					cmd.Println("role transcripts excluded; add --transcripts to include them (they can carry secrets agents echoed)")
				}
			}
			if fails > 0 {
				return fmt.Errorf("%d check(s) failed", fails)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&cfgPath, "config", "", "orchestration config path (default "+config.DefaultFile+", else built-in)")
	cmd.Flags().StringVar(&bundle, "bundle", "", "write a debug bundle (tar.gz): doctor output, event and server logs, session state, config")
	cmd.Flags().Lookup("bundle").NoOptDefVal = "auto"
	cmd.Flags().BoolVar(&transcripts, "transcripts", false, "include per-role transcripts in the bundle (they can carry secrets agents echoed)")
	return cmd
}

// runDoctor prints one line per check and returns the number of failures.
func runDoctor(out io.Writer, cfgPath string) int {
	fails := 0
	report := func(level, name, msg string) {
		if level == "FAIL" {
			fails++
		}
		fmt.Fprintf(out, "%-4s  %-14s %s\n", level, name, msg)
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		report("FAIL", "config", err.Error())
		return fails
	}
	report("OK", "config", fmt.Sprintf("%d role(s) loaded", len(cfg.Roles)))
	for _, w := range cfg.Warnings {
		report("WARN", "config", w)
	}

	verdictWarned := map[string]bool{}
	for _, r := range cfg.Roles {
		if _, err := exec.LookPath(r.Command); err != nil {
			report("FAIL", "role:"+r.Name, fmt.Sprintf("command %q not found in PATH (shell aliases do not resolve)", r.Command))
		} else {
			report("OK", "role:"+r.Name, r.Command)
		}
		if r.Model != "" && r.ModelFlag == nil && !modelAwareCLI[filepath.Base(r.Command)] {
			report("WARN", "role:"+r.Name, fmt.Sprintf("model %q is passed as --model but %q is not a known model-aware CLI; set model_flag to the right flag, or \"\" to not pass it", r.Model, r.Command))
		}
		if filepath.Base(r.Command) == "claude" {
			verb := "work-done"
			if r.Start {
				verb = "delegate"
			}
			if !claudeVerbAllowed(r.Args, verb) {
				report("WARN", "permission:"+r.Name, fmt.Sprintf("claude will stop at a permission prompt on \"choragos %s\"; end args with \"--allowedTools\", \"Bash(choragos %s *)\" (docs/teams.md)", verb, verb))
			}
		}
		if r.Worktree {
			level, msg := worktreeCheck(r)
			report(level, "worktree:"+r.Name, msg)
		}
		for p, owner := range cfg.OwnedFiles() {
			if owner != r.Name && ownershipWriteHint(r.Prompt, filepath.Base(p)) {
				report("WARN", "ownership:"+r.Name, fmt.Sprintf("prompt_template seems to instruct writing %q, which %q owns; that instruction belongs on the owner", filepath.Base(p), owner))
			}
		}
		if r.Judge == "" {
			continue
		}
		for _, j := range cfg.Roles {
			if j.Name == r.Judge && filepath.Base(j.Command) == "claude" && !claudeVerdictAllowed(j.Args) && !verdictWarned[j.Name] {
				verdictWarned[j.Name] = true
				report("WARN", "permission:"+j.Name, "claude will stop at a permission prompt writing its verdict; add \"Edit(/.choragos/judge-verdict-*)\" after \"--allowedTools\" (docs/teams.md)")
			}
			if j.Name == r.Judge && j.Command == r.Command && j.Model == r.Model {
				report("WARN", "judge:"+r.Name, fmt.Sprintf("judge %q runs the same command and model as the role it scores; same-vendor judging tends to self-agree, consider another agent or model", r.Judge))
			}
		}
	}

	sock := ipc.SocketPath()
	switch {
	case len(sock) > maxSocketPath:
		report("FAIL", "socket", fmt.Sprintf("%s is %d chars; unix sockets cap at ~104, set CHORAGOS_SOCK to a shorter path", sock, len(sock)))
	default:
		if f, err := os.CreateTemp(filepath.Dir(sock), ".choragos-doctor-*"); err != nil {
			report("FAIL", "socket", fmt.Sprintf("socket dir not writable: %v", err))
		} else {
			_ = f.Close()
			_ = os.Remove(f.Name())
			report("OK", "socket", sock)
		}
	}

	term := os.Getenv("TERM")
	switch term {
	case "", "dumb":
		report("FAIL", "terminal", fmt.Sprintf("TERM=%q; the deck needs an interactive terminal", term))
	default:
		report("OK", "terminal", "TERM="+term)
	}

	if cfg.Sphragis.IsEnabled() {
		if sphragis.Healthy(cfg.Sphragis.Addr) {
			report("OK", "sphragis", "gateway already healthy at "+cfg.Sphragis.Addr)
		} else if _, err := exec.LookPath(cfg.Sphragis.Command); err == nil {
			report("OK", "sphragis", cfg.Sphragis.Command+" in PATH; serve will start the gateway")
		} else if cfg.Sphragis.Enabled == nil {
			report("WARN", "sphragis", fmt.Sprintf("%q not in PATH; serve will run with the gateway off (set [sphragis] enabled = true to require it)", cfg.Sphragis.Command))
		} else {
			report("FAIL", "sphragis", fmt.Sprintf("gateway enabled but %q not in PATH (serve would fail closed)", cfg.Sphragis.Command))
		}
	} else {
		report("WARN", "sphragis", "gateway disabled; agent traffic is not routed or audited")
	}

	if !cfg.Checkpoints.IsEnabled() {
		report("WARN", "checkpoints", "disabled in config; delegations will not be snapshotted")
	} else if ok, reason := checkpoint.New(".").Active(); ok {
		report("OK", "checkpoints", "git repository; delegations snapshot the workspace")
	} else {
		report("WARN", "checkpoints", reason+"; delegations will not be snapshotted")
	}

	if listen := cfg.Metrics.Listen; listen == "" {
		report("OK", "metrics", "off (no [metrics] listen)")
	} else {
		if ln, err := net.Listen("tcp", listen); err != nil {
			report("WARN", "metrics", fmt.Sprintf("cannot listen on %s (%v); serve will run without metrics", listen, err))
		} else {
			_ = ln.Close()
			report("OK", "metrics", listen+" bindable")
		}
		if host, _, _ := net.SplitHostPort(listen); host != "localhost" && !net.ParseIP(host).IsLoopback() {
			report("WARN", "metrics", "listen on a non-loopback address exposes the endpoint without auth")
		}
	}
	return fails
}
