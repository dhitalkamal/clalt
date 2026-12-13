package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/dhitalkamal/clalt/internal/limits"
)

var t0 = time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)

func win(pct float64, in time.Duration) *limits.WindowOut {
	return &limits.WindowOut{UsedPct: pct, ResetsAt: t0.Add(in)}
}

// fake is a backend over made-up accounts: work is busy, play has room.
func fake() Backend {
	fill := t0.Add(90 * time.Minute)
	accts := []limits.AccountOut{
		{ID: "acc-1", Label: "play", Limits: limits.LimitsOut{FiveHour: win(20, 4*time.Hour), SevenDay: win(10, 100*time.Hour)}},
		{ID: "acc-2", Label: "work", Limits: limits.LimitsOut{FiveHour: win(70, time.Hour), SevenDay: win(40, 50*time.Hour)},
			Forecast: limits.ForecastOut{FiveHourAt: &fill, PacePctPerHour: 22.5}},
		{ID: "acc-3", Label: "idle-acct"},
	}
	return Backend{
		Now:      func() time.Time { return t0 },
		Accounts: func() ([]limits.AccountOut, error) { return accts, nil },
	}
}

// call runs one tools/call and returns the result map.
func call(t *testing.T, b Backend, name, args string) map[string]any {
	t.Helper()
	line := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, args)
	got := talk(t, b, line)
	if len(got) != 1 || got[0].Error != nil {
		t.Fatalf("call %s: %+v", name, got)
	}
	return got[0].Result
}

// texts is the text of each content item of a tool result.
func texts(t *testing.T, res map[string]any) []string {
	t.Helper()
	var out []string
	for _, c := range res["content"].([]any) {
		m := c.(map[string]any)
		if m["type"] != "text" {
			t.Fatalf("content type = %v", m["type"])
		}
		out = append(out, m["text"].(string))
	}
	return out
}

// payload is the JSON item of a tool result, the summary line being the first.
func payload(t *testing.T, res map[string]any) map[string]any {
	t.Helper()
	tx := texts(t, res)
	if len(tx) != 2 || strings.Contains(tx[0], "\n") {
		t.Fatalf("content = %q, want a one-line summary then json", tx)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(tx[1]), &m); err != nil {
		t.Fatalf("second item is not json: %v", err)
	}
	if strings.Contains(tx[1], "\n") {
		t.Errorf("json is not compact")
	}
	return m
}

func TestToolsListIsTheReadOnlySet(t *testing.T) {
	got := talk(t, fake(), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	tools := got[0].Result["tools"].([]any)
	var names []string
	for _, x := range tools {
		m := x.(map[string]any)
		names = append(names, m["name"].(string))
		ann := m["annotations"].(map[string]any)
		if ann["readOnlyHint"] != true || ann["destructiveHint"] != false {
			t.Errorf("%v annotations = %v, want read only", m["name"], ann)
		}
		sch := m["inputSchema"].(map[string]any)
		if sch["type"] != "object" {
			t.Errorf("%v inputSchema = %v", m["name"], sch)
		}
		if m["description"] == "" {
			t.Errorf("%v has no description", m["name"])
		}
	}
	sort.Strings(names)
	want := []string{"best_account", "limits"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Errorf("tools = %v, want exactly %v (read-only, nothing that writes)", names, want)
	}
}

func TestLimitsReportsEachAccountAndTheForecast(t *testing.T) {
	res := call(t, fake(), "limits", `{}`)
	if res["isError"] == true {
		t.Fatalf("error: %v", res)
	}
	p := payload(t, res)
	accts := p["accounts"].([]any)
	if len(accts) != 3 {
		t.Fatalf("accounts = %d", len(accts))
	}
	work := accts[1].(map[string]any)
	if work["label"] != "work" || work["fiveHour"].(map[string]any)["usedPct"] != 70.0 {
		t.Errorf("work = %v", work)
	}
	if work["forecast"].(map[string]any)["fiveHourAt"] == nil {
		t.Errorf("forecast lost: %v", work)
	}
	if accts[2].(map[string]any)["fiveHour"] != nil {
		t.Errorf("an account with no reading must say null, not 0: %v", accts[2])
	}
	line := texts(t, res)[0]
	for _, want := range []string{"play", "work", "70%", "no reading"} {
		if !strings.Contains(line, want) {
			t.Errorf("summary %q lacks %q", line, want)
		}
	}
}

func TestBestAccountPicksTheMostFiveHourRoom(t *testing.T) {
	res := call(t, fake(), "best_account", `{}`)
	p := payload(t, res)
	best := p["best"].(map[string]any)
	if best["label"] != "play" || best["fiveHourLeftPct"] != 80.0 {
		t.Errorf("best = %v", best)
	}
	if !strings.Contains(p["why"].(string), "80%") {
		t.Errorf("why = %v", p["why"])
	}
}

func TestBestAccountSkipsAWeekExhaustedAccount(t *testing.T) {
	b := fake()
	accts, _ := b.Accounts()
	accts[0].Limits.SevenDay = win(100, 10*time.Hour)
	b.Accounts = func() ([]limits.AccountOut, error) { return accts, nil }
	best := payload(t, call(t, b, "best_account", `{}`))["best"].(map[string]any)
	if best["label"] != "work" {
		t.Errorf("best = %v, want work since play has used its week", best)
	}
}

func TestBestAccountWithNoReadingsSaysSo(t *testing.T) {
	b := Backend{Now: fake().Now, Accounts: func() ([]limits.AccountOut, error) {
		return []limits.AccountOut{{ID: "a", Label: "solo"}}, nil
	}}
	res := call(t, b, "best_account", `{}`)
	p := payload(t, res)
	if p["best"] != nil || res["isError"] == true {
		t.Errorf("reply = %v", p)
	}
	if !strings.Contains(texts(t, res)[0], "no") {
		t.Errorf("summary = %q", texts(t, res)[0])
	}
}

func TestToolFailuresAreToolErrorsNotProtocolErrors(t *testing.T) {
	b := Backend{Accounts: func() ([]limits.AccountOut, error) { return nil, errors.New("no state at /home/x") }}
	for _, tool := range []string{"limits", "best_account"} {
		res := call(t, b, tool, `{}`)
		if res["isError"] != true || strings.Contains(strings.Join(texts(t, res), ""), "/home/x") {
			t.Errorf("%s: %v", tool, res)
		}
	}
}

func TestUnknownToolAndBadParamsAreProtocolErrors(t *testing.T) {
	got := talk(t, fake(),
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"delete_account","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":"nope"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{}}`)
	for i, r := range got {
		if r.Error == nil || r.Error.Code != -32602 {
			t.Errorf("reply %d = %+v, want -32602", i, r)
		}
	}
}

func TestNoToolEverPrintsAnEmail(t *testing.T) {
	b := fake()
	accts, _ := b.Accounts()
	accts[0].Label = "me@example.com"
	b.Accounts = func() ([]limits.AccountOut, error) { return accts, nil }
	for _, tool := range []string{"limits", "best_account"} {
		tx := strings.Join(texts(t, call(t, b, tool, `{}`)), "")
		if strings.Contains(tx, "@") {
			t.Errorf("%s printed an at sign: %s", tool, tx)
		}
	}
}

func TestLimitsAndBestAccountTakeNoArguments(t *testing.T) {
	got := talk(t, fake(), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	for _, x := range got[0].Result["tools"].([]any) {
		m := x.(map[string]any)
		sch := m["inputSchema"].(map[string]any)
		props, _ := sch["properties"].(map[string]any)
		if len(props) != 0 || sch["additionalProperties"] != false {
			t.Errorf("%v schema = %v, want no arguments", m["name"], sch)
		}
	}
}
