// SPDX-License-Identifier: Apache-2.0

package deck

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
)

// reportRow aggregates one role's activity across a run's event log.
type reportRow struct {
	role        string
	tasks, done int
	busy        time.Duration
	first, last time.Time
	usage       roleUsage
	hasTokens   bool
	costUSD     float64
	hasCost     bool
	budgetUSD   float64
	exceeded    bool
	retries     int // check or judge retry rounds delivered to this builder
	waits       int // times the role blocked on a user prompt
	waited      time.Duration
}

// Report summarizes an events.log into a per-role activity table on w.
// By default only the last run is covered; all extends to the whole file.
func Report(path string, w io.Writer, all bool) error {
	log, err := readEventLog(path, all)
	if err != nil {
		return err
	}
	return writeReport(w, log, path)
}

// ReportJSON emits the same summary as a stable JSON document on w.
func ReportJSON(path string, w io.Writer, all bool) error {
	log, err := readEventLog(path, all)
	if err != nil {
		return err
	}
	return writeReportJSON(w, log, path)
}

// readEventLog loads the log, cut at the final "deck starting" marker unless all.
func readEventLog(path string, all bool) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read event log: %w", err)
	}
	log := string(data)
	if all {
		return log, nil
	}
	if !strings.Contains(log, `msg="deck starting"`) {
		// the run rotated mid-way: its start sits in the previous file
		if prev, err := os.ReadFile(path + ".1"); err == nil {
			log = string(prev) + log
		}
	}
	if i := strings.LastIndex(log, `msg="deck starting"`); i >= 0 {
		if j := strings.LastIndexByte(log[:i], '\n'); j >= 0 {
			return log[j+1:], nil
		}
	}
	return log, nil
}

// reportData is the aggregated run summary shared by the text and JSON renderers.
type reportData struct {
	start, end time.Time
	dir        string
	order      []string
	rows       map[string]*reportRow
}

// aggregateReport parses event lines into the per-role summary.
func aggregateReport(log, path string) (reportData, error) {
	rows := map[string]*reportRow{}
	var order []string
	row := func(name string) *reportRow {
		if r, ok := rows[name]; ok {
			return r
		}
		r := &reportRow{role: name}
		rows[name] = r
		order = append(order, name)
		return r
	}
	touch := func(r *reportRow, t time.Time) {
		if r.first.IsZero() || t.Before(r.first) {
			r.first = t
		}
		if t.After(r.last) {
			r.last = t
		}
	}
	type openTask struct {
		role string
		at   time.Time
	}
	pending := map[string]openTask{}
	var start, end time.Time
	var dir string
	for _, line := range strings.Split(log, "\n") {
		kv := parseLogfmt(line)
		t, err := time.Parse(time.RFC3339Nano, kv["time"])
		if err != nil {
			continue
		}
		if start.IsZero() {
			start = t
		}
		end = t
		switch kv["msg"] {
		case "deck starting":
			if dir == "" {
				dir = kv["dir"]
			}
		case "delegate":
			r := row(kv["to"])
			r.tasks++
			touch(r, t)
			if id := kv["id"]; id != "" {
				pending[id] = openTask{role: kv["to"], at: t}
			}
		case "work-done":
			if o, ok := pending[kv["id"]]; ok {
				delete(pending, kv["id"])
				r := row(o.role)
				r.done++
				r.busy += t.Sub(o.at)
				touch(r, t)
			}
		case "judge retry":
			if name := kv["builder"]; name != "" {
				row(name).retries++
			}
		case "waiting for input":
			r := row(kv["role"])
			r.waits++
			touch(r, t)
		case "input answered":
			r := row(kv["role"])
			if d, err := time.ParseDuration(kv["waited"]); err == nil {
				r.waited += d
			}
			touch(r, t)
		case "tokens":
			r := row(kv["role"])
			r.usage = roleUsage{
				In:            parseCount(kv["in"]),
				Out:           parseCount(kv["out"]),
				CacheCreation: parseCount(kv["cache_creation"]),
				CacheRead:     parseCount(kv["cache_read"]),
			}
			r.hasTokens = true
			if c, err := strconv.ParseFloat(kv["cost"], 64); err == nil {
				r.costUSD, r.hasCost = c, true
			}
		case "budget exceeded":
			r := row(kv["role"])
			touch(r, t)
			if b, err := strconv.ParseFloat(kv["budget"], 64); err == nil {
				r.budgetUSD, r.exceeded = b, true
			}
		default:
			if name := kv["role"]; name != "" {
				touch(row(name), t)
			}
		}
	}
	if start.IsZero() {
		return reportData{}, fmt.Errorf("no events found in %s", path)
	}
	return reportData{start: start, end: end, dir: dir, order: order, rows: rows}, nil
}

// writeReport renders the per-role table.
func writeReport(w io.Writer, log, path string) error {
	d, err := aggregateReport(log, path)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "run %s · wall %s", d.start.Format("2006-01-02 15:04:05"), d.end.Sub(d.start).Round(time.Second))
	if d.dir != "" {
		fmt.Fprintf(w, " · %s", d.dir)
	}
	fmt.Fprintln(w)
	tw := tabwriter.NewWriter(w, 2, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ROLE\tTASKS\tDONE\tRETRIES\tBUSY\tAVG\tWAITS\tWAITED\tFIRST\tLAST\tTOKENS\tCOST")
	open := 0
	for _, name := range d.order {
		r := d.rows[name]
		open += r.tasks - r.done
		fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%s\t%s\t%d\t%s\t%s\t%s\t%s\t%s\n",
			r.role, r.tasks, r.done, r.retries, reportDur(r.busy, r.done > 0), reportAvg(r.busy, r.done),
			r.waits, reportDur(r.waited, r.waits > 0),
			reportClock(r.first), reportClock(r.last), reportTokens(r), reportCost(r))
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if open > 0 {
		fmt.Fprintf(w, "%d task(s) never reported work-done\n", open)
	}
	for _, name := range d.order {
		if r := d.rows[name]; r.exceeded {
			fmt.Fprintf(w, "budget exceeded: %s ($%.2f)\n", r.role, r.budgetUSD)
		}
	}
	return nil
}

// reportCost renders the last priced cost snapshot, or - when pricing never applied.
func reportCost(r *reportRow) string {
	if !r.hasCost {
		return "-"
	}
	return fmt.Sprintf("$%.2f", r.costUSD)
}

// jsonReport is the stable schema of report --json; fields with no data are explicit nulls.
type jsonReport struct {
	Start       time.Time  `json:"start"`
	End         time.Time  `json:"end"`
	WallSeconds float64    `json:"wall_seconds"`
	Dir         *string    `json:"dir"`
	OpenTasks   int        `json:"open_tasks"`
	Roles       []jsonRole `json:"roles"`
}

type jsonRole struct {
	Role        string      `json:"role"`
	Tasks       int         `json:"tasks"`
	Done        int         `json:"done"`
	Retries     int         `json:"retries"`
	InputWaits  int         `json:"input_waits"`
	WaitedSecs  float64     `json:"input_waited_seconds"`
	BusySeconds *float64    `json:"busy_seconds"`
	AvgSeconds  *float64    `json:"avg_seconds"`
	First       *time.Time  `json:"first"`
	Last        *time.Time  `json:"last"`
	Tokens      *jsonTokens `json:"tokens"`
	CostUSD     *float64    `json:"cost_usd"`
	BudgetUSD   *float64    `json:"budget_usd"`
}

type jsonTokens struct {
	In            int64 `json:"in"`
	Out           int64 `json:"out"`
	CacheCreation int64 `json:"cache_creation"`
	CacheRead     int64 `json:"cache_read"`
}

// writeReportJSON renders the summary as indented JSON.
func writeReportJSON(w io.Writer, log, path string) error {
	d, err := aggregateReport(log, path)
	if err != nil {
		return err
	}
	out := jsonReport{Start: d.start, End: d.end, WallSeconds: d.end.Sub(d.start).Seconds(), Roles: []jsonRole{}}
	if d.dir != "" {
		out.Dir = &d.dir
	}
	for _, name := range d.order {
		r := d.rows[name]
		out.OpenTasks += r.tasks - r.done
		jr := jsonRole{Role: r.role, Tasks: r.tasks, Done: r.done, Retries: r.retries, InputWaits: r.waits, WaitedSecs: r.waited.Seconds()}
		if r.done > 0 {
			busy := r.busy.Seconds()
			avg := busy / float64(r.done)
			jr.BusySeconds, jr.AvgSeconds = &busy, &avg
		}
		if !r.first.IsZero() {
			first := r.first
			jr.First = &first
		}
		if !r.last.IsZero() {
			last := r.last
			jr.Last = &last
		}
		if r.hasTokens {
			jr.Tokens = &jsonTokens{In: r.usage.In, Out: r.usage.Out,
				CacheCreation: r.usage.CacheCreation, CacheRead: r.usage.CacheRead}
		}
		if r.hasCost {
			c := r.costUSD
			jr.CostUSD = &c
		}
		if r.exceeded {
			b := r.budgetUSD
			jr.BudgetUSD = &b
		}
		out.Roles = append(out.Roles, jr)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// parseLogfmt splits one slog text line into key=value pairs, unquoting quoted values.
func parseLogfmt(line string) map[string]string {
	out := map[string]string{}
	rest := strings.TrimSpace(line)
	for rest != "" {
		key, tail, ok := strings.Cut(rest, "=")
		if !ok || key == "" || strings.ContainsAny(key, " \"") {
			break
		}
		var val string
		if strings.HasPrefix(tail, `"`) {
			val, tail, ok = cutQuoted(tail)
			if !ok {
				break
			}
		} else {
			val, tail, _ = strings.Cut(tail, " ")
		}
		out[key] = val
		rest = strings.TrimLeft(tail, " ")
	}
	return out
}

// cutQuoted unquotes the leading Go-quoted string and returns the remainder.
func cutQuoted(s string) (string, string, bool) {
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			v, err := strconv.Unquote(s[:i+1])
			if err != nil {
				return "", "", false
			}
			return v, s[i+1:], true
		}
	}
	return "", "", false
}

func parseCount(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

func reportDur(d time.Duration, has bool) string {
	if !has {
		return "-"
	}
	return d.Round(time.Second).String()
}

func reportAvg(d time.Duration, done int) string {
	if done == 0 {
		return "-"
	}
	return (d / time.Duration(done)).Round(time.Second).String()
}

func reportClock(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Format("15:04:05")
}

// reportTokens renders the last cumulative snapshot, or n/a when the gateway never reported.
func reportTokens(r *reportRow) string {
	if !r.hasTokens {
		return "n/a"
	}
	u := r.usage
	return "↑" + formatTokens(u.In+u.CacheCreation+u.CacheRead) + " ↓" + formatTokens(u.Out)
}
