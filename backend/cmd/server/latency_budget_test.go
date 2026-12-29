//go:build latency

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Per-call latencies from trace 36447325e78e006ac816a02fb971ab10 (2026-12-23),
// the mean of each kind of call; FCM, IMAP and OIDC were not in it and are assumed.
const (
	githubAuthLatency = 330 * time.Millisecond
	githubAPILatency  = 437 * time.Millisecond
	platformLatency   = 606 * time.Millisecond
	fcmLatency        = 200 * time.Millisecond
	imapLatency       = 150 * time.Millisecond
	oidcLatency       = 200 * time.Millisecond
)

// The reasons for these values, and what may change them, are in
// docs/engineering/api-latency-tests.md.
const (
	limitLocal     = 500 * time.Millisecond
	limitExternal  = 2 * time.Second
	limitAggregate = 5 * time.Second
)

const latencyAttempts = 3

type measurement struct {
	Start time.Time
	End   time.Time
	Calls []boundaryCall
}

func (m measurement) elapsed() time.Duration { return m.End.Sub(m.Start) }

func (m measurement) serialWait() time.Duration {
	var sum time.Duration
	for _, c := range m.Calls {
		sum += c.Latency
	}
	return sum
}

// externalWait is how long the request had at least one external call open,
// counting each call at its set latency: overlapping calls count once, and time
// a loaded machine added does not count at all.
func (m measurement) externalWait() time.Duration {
	calls := append([]boundaryCall{}, m.Calls...)
	sort.Slice(calls, func(i, j int) bool { return calls[i].Start.Before(calls[j].Start) })
	var total time.Duration
	var covered time.Time
	for _, c := range calls {
		start, end := c.Start, c.Start.Add(c.Latency)
		if start.Before(covered) {
			start = covered
		}
		if end.After(m.End) {
			end = m.End
		}
		if end.After(start) {
			total += end.Sub(start)
			covered = end
		}
	}
	return total
}

type verdict struct {
	Limit    time.Duration
	Attempts []measurement
	Exceeded bool
}

func (v verdict) best() measurement {
	best := v.Attempts[0]
	for _, m := range v.Attempts[1:] {
		if m.elapsed() < best.elapsed() {
			best = m
		}
	}
	return best
}

// judge fails a request whose external waits alone pass the limit at once: they
// are fixed by the calls it made, so no machine is fast enough. Anything else
// over the limit can be a busy machine, and has to repeat on every attempt.
func judge(limit time.Duration, measure func(attempt int) measurement) verdict {
	v := verdict{Limit: limit}
	for attempt := 1; attempt <= latencyAttempts; attempt++ {
		m := measure(attempt)
		v.Attempts = append(v.Attempts, m)
		if m.elapsed() <= limit {
			return v
		}
		if m.externalWait() > limit {
			break
		}
	}
	v.Exceeded = true
	return v
}

var callNumber = regexp.MustCompile(`\b([0-9a-f]{40}|\d+)\b`)

func (v verdict) explain(route, scenario string) string {
	m := v.best()
	var b strings.Builder
	fmt.Fprintf(&b, "응답 시간 상한 초과\n  API: %s\n  시나리오: %s\n  측정 구간: 요청 송신 → 응답 본문 끝\n", route, scenario)
	fmt.Fprintf(&b, "  상한: %d ms\n  측정: %d ms (시도별:", v.Limit.Milliseconds(), m.elapsed().Milliseconds())
	for _, a := range v.Attempts {
		fmt.Fprintf(&b, " %d", a.elapsed().Milliseconds())
	}
	fmt.Fprintf(&b, ")\n  외부 호출: %d회 · 합계 %d ms · 겹침을 뺀 대기 %d ms · 그 밖 %d ms\n",
		len(m.Calls), m.serialWait().Milliseconds(), m.externalWait().Milliseconds(), (m.elapsed() - m.externalWait()).Milliseconds())

	type group struct {
		count int
		sum   time.Duration
	}
	groups := map[string]*group{}
	for _, c := range m.Calls {
		path, _, _ := strings.Cut(c.Path, "?")
		key := c.Boundary + " " + c.Method + " " + callNumber.ReplaceAllString(path, "N")
		if groups[key] == nil {
			groups[key] = &group{}
		}
		groups[key].count++
		groups[key].sum += c.Latency
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if groups[keys[i]].sum != groups[keys[j]].sum {
			return groups[keys[i]].sum > groups[keys[j]].sum
		}
		return keys[i] < keys[j]
	})
	b.WriteString("  호출별 합계:\n")
	for _, key := range keys {
		fmt.Fprintf(&b, "    %5d ms  %2d회  %s\n", groups[key].sum.Milliseconds(), groups[key].count, key)
	}
	b.WriteString("  호출 순서 (시작 · 걸린 시간):\n")
	for _, c := range m.Calls {
		fmt.Fprintf(&b, "    +%5d ms  %4d ms  %s %s %s → %d\n",
			c.Start.Sub(m.Start).Milliseconds(), c.End.Sub(c.Start).Milliseconds(), c.Boundary, c.Method, c.Path, c.Status)
	}
	return b.String()
}

type latencyRow struct {
	Route          string `json:"route"`
	Scenario       string `json:"scenario"`
	Result         string `json:"result"`
	LimitMS        int64  `json:"limit_ms"`
	MeasuredMS     int64  `json:"measured_ms"`
	Attempts       int    `json:"attempts"`
	ExternalCalls  int    `json:"external_calls"`
	ExternalSumMS  int64  `json:"external_sum_ms"`
	ExternalWaitMS int64  `json:"external_wait_ms"`
}

const (
	resultPass     = "pass"
	resultExceeded = "exceeded"
	resultBroken   = "broken"
)

type latencyReport struct {
	Registered int          `json:"registered_routes"`
	Covered    int          `json:"covered_routes"`
	Missing    []string     `json:"missing_routes"`
	Stale      []string     `json:"stale_routes"`
	Rows       []latencyRow `json:"scenarios"`
}

func (r *latencyReport) add(s scenario, v verdict, broken bool) {
	row := latencyRow{Route: s.Route, Scenario: s.Name, Result: resultPass, LimitMS: s.Limit.Milliseconds(), Attempts: len(v.Attempts)}
	if len(v.Attempts) > 0 {
		m := v.best()
		row.MeasuredMS, row.ExternalCalls = m.elapsed().Milliseconds(), len(m.Calls)
		row.ExternalSumMS, row.ExternalWaitMS = m.serialWait().Milliseconds(), m.externalWait().Milliseconds()
	}
	switch {
	case broken:
		row.Result = resultBroken
	case v.Exceeded:
		row.Result = resultExceeded
	}
	r.Rows = append(r.Rows, row)
}

func (r *latencyReport) markdown() string {
	var b strings.Builder
	counts := map[string]int{}
	for _, row := range r.Rows {
		counts[row.Result]++
	}
	fmt.Fprintf(&b, "## API 응답 시간 통합 테스트\n\n등록 API %d개 중 %d개 적용 · 시나리오 %d개 — 통과 %d · 상한 초과 %d · 오류 %d\n\n",
		r.Registered, r.Covered, len(r.Rows), counts[resultPass], counts[resultExceeded], counts[resultBroken])
	for _, list := range []struct {
		title  string
		routes []string
	}{{"시나리오가 없는 API", r.Missing}, {"라우터에 없는 시나리오", r.Stale}} {
		if len(list.routes) > 0 {
			fmt.Fprintf(&b, "%s: `%s`\n\n", list.title, strings.Join(list.routes, "`, `"))
		}
	}
	b.WriteString("| 결과 | API | 시나리오 | 상한 ms | 측정 ms | 외부 호출 | 호출 합계 ms | 겹침 뺀 대기 ms |\n|---|---|---|---:|---:|---:|---:|---:|\n")
	rows := append([]latencyRow{}, r.Rows...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Result != resultPass && rows[j].Result == resultPass })
	for _, row := range rows {
		fmt.Fprintf(&b, "| %s | `%s` | %s | %d | %d | %d | %d | %d |\n", row.Result, row.Route, row.Scenario,
			row.LimitMS, row.MeasuredMS, row.ExternalCalls, row.ExternalSumMS, row.ExternalWaitMS)
	}
	return b.String()
}

func (r *latencyReport) write(dir string) error {
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "api-latency.json"), raw, 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "api-latency.md"), []byte(r.markdown()), 0o644)
}
