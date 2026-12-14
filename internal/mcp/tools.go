package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dhitalkamal/clalt/internal/limits"
)

// tool is one read-only tool: its definition and what it runs.
type tool struct {
	name, title, desc string
	props             map[string]any
	run               func(b Backend, args json.RawMessage) (line string, data any, err error)
}

// toolErr is a failure whose text is safe to show the model. anything else
// is logged and shown as a generic message, so paths never leave the machine.
type toolErr string

func (e toolErr) Error() string { return string(e) }

var tools = []tool{
	{name: "limits", title: "Account limits", run: runLimits,
		desc: "Per account: 5h and 7d usage percent, when each window resets, and when the 5h window fills at the current pace. An account with no reading says null, which is not 0 percent."},
}

func toolDefs() []any {
	out := make([]any, 0, len(tools))
	for _, t := range tools {
		schema := map[string]any{"type": "object", "additionalProperties": false}
		schema["properties"] = map[string]any{}
		if t.props != nil {
			schema["properties"] = t.props
		}
		out = append(out, map[string]any{
			"name": t.name, "title": t.title, "description": t.desc, "inputSchema": schema,
			"annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false},
		})
	}
	return out
}

// callTool runs a tools/call. a bad request is a protocol error, a tool that
// fails is a result with isError so the model can read it.
func callTool(params json.RawMessage, b Backend) (map[string]any, *rpcError) {
	var p struct {
		Name string          `json:"name"`
		Args json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.Name == "" {
		return nil, &rpcError{Code: codeBadParams, Message: "tools/call needs a tool name"}
	}
	for _, t := range tools {
		if t.name != p.Name {
			continue
		}
		line, data, err := t.run(b, p.Args)
		if err != nil {
			msg := "could not read the clalt data"
			var te toolErr
			if errors.As(err, &te) {
				msg = te.Error()
			} else {
				b.logf("%s failed: %v", t.name, err)
			}
			return map[string]any{"content": []any{text(msg)}, "isError": true}, nil
		}
		body, err := json.Marshal(data)
		if err != nil {
			b.logf("%s encode failed: %v", t.name, err)
			return map[string]any{"content": []any{text("could not encode the reply")}, "isError": true}, nil
		}
		return map[string]any{"content": []any{text(line), text(string(body))}, "isError": false}, nil
	}
	return nil, &rpcError{Code: codeBadParams, Message: "unknown tool: " + one(p.Name)}
}

func text(s string) map[string]any { return map[string]any{"type": "text", "text": s} }

// one keeps a client-chosen name to a short single line before echoing it.
func one(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 60 {
		s = s[:60]
	}
	return s
}

// ---- limits ----

type windowView struct {
	UsedPct  float64   `json:"usedPct"`
	LeftPct  float64   `json:"leftPct"`
	ResetsAt time.Time `json:"resetsAt"`
	ResetsIn string    `json:"resetsIn"`
}

type limitsView struct {
	ID       string             `json:"id"`
	Label    string             `json:"label"`
	FiveHour *windowView        `json:"fiveHour"`
	SevenDay *windowView        `json:"sevenDay"`
	ReadAt   *time.Time         `json:"readAt"`
	Forecast limits.ForecastOut `json:"forecast"`
}

func view(w *limits.WindowOut, now time.Time) *windowView {
	if w == nil {
		return nil
	}
	return &windowView{UsedPct: w.UsedPct, LeftPct: round1(100 - w.UsedPct), ResetsAt: w.ResetsAt, ResetsIn: dur(w.ResetsAt.Sub(now))}
}

func round1(f float64) float64 { return float64(int(f*10+0.5)) / 10 }

func accountViews(b Backend) ([]limitsView, error) {
	accts, err := b.Accounts()
	if err != nil {
		return nil, err
	}
	now := b.now()
	out := make([]limitsView, 0, len(accts))
	for _, a := range accts {
		out = append(out, limitsView{
			ID: limits.NoEmail(a.ID), Label: limits.NoEmail(a.Label),
			FiveHour: view(a.Limits.FiveHour, now), SevenDay: view(a.Limits.SevenDay, now),
			ReadAt: a.Limits.ReadAt, Forecast: a.Forecast,
		})
	}
	return out, nil
}

func runLimits(b Backend, _ json.RawMessage) (string, any, error) {
	views, err := accountViews(b)
	if err != nil {
		return "", nil, err
	}
	if len(views) == 0 {
		return "no accounts", map[string]any{"now": b.now().UTC(), "accounts": views}, nil
	}
	parts := make([]string, 0, len(views))
	for _, v := range views {
		if v.FiveHour == nil && v.SevenDay == nil {
			parts = append(parts, v.Label+" no reading")
			continue
		}
		s := v.Label
		if v.FiveHour != nil {
			s += fmt.Sprintf(" 5h %s%% (resets in %s", pct(v.FiveHour.UsedPct), v.FiveHour.ResetsIn)
			if v.Forecast.FiveHourAt != nil {
				s += ", full in " + dur(v.Forecast.FiveHourAt.Sub(b.now()))
			}
			s += ")"
		}
		if v.SevenDay != nil {
			s += fmt.Sprintf(" 7d %s%%", pct(v.SevenDay.UsedPct))
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, "; "), map[string]any{"now": b.now().UTC(), "accounts": views}, nil
}

// ---- small formatters ----

func pct(f float64) string {
	if f == float64(int(f)) {
		return fmt.Sprintf("%d", int(f))
	}
	return fmt.Sprintf("%.1f", f)
}

// dur is a short span like 2h10m, 45m or 3d4h; negative is now.
func dur(d time.Duration) string {
	if d < time.Minute {
		return "under a minute"
	}
	m := int(d.Minutes())
	switch {
	case m >= 48*60:
		return fmt.Sprintf("%dd%dh", m/(24*60), m%(24*60)/60)
	case m >= 60:
		return fmt.Sprintf("%dh%02dm", m/60, m%60)
	}
	return fmt.Sprintf("%dm", m)
}
