package main

import (
	"encoding/json"
	"testing"

	"github.com/Automata-Harness/automata-plugin-sdk"
)

func callHandle(t *testing.T, method string, params any) (any, error) {
	t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatalf("marshal params: %v", err)
	}
	return handle(method, raw)
}

func asMap(t *testing.T, value any) map[string]any {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("unmarshal result: %v", err)
	}
	return out
}

func TestDescribeRendersGoalSidebarPanel(t *testing.T) {
	goal := map[string]any{
		"objective": "Ship the goal plugin", "status": "active",
		"tokens_used": float64(250), "token_budget": float64(1000),
		"turns_used": float64(2), "turn_budget": float64(24),
	}
	result, err := callHandle(t, "ui.control", map[string]any{
		"action": map[string]any{
			"type": "describe", "context": map[string]any{"goal": goal},
		},
	})
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	doc := asMap(t, result)
	if doc["label"] != "Session goal" {
		t.Fatalf("unexpected label: %#v", doc["label"])
	}
	panels := doc["sidebar"].([]any)
	if len(panels) != 1 {
		t.Fatalf("expected one panel, got %d", len(panels))
	}
	panel := panels[0].(map[string]any)
	if panel["id"] != "goal" || panel["title"] != "Goal" || panel["plugin"] != "automata-goal" {
		t.Fatalf("unexpected panel: %#v", panel)
	}
	items := panel["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("expected three items, got %d", len(items))
	}
	first := items[0].(map[string]any)
	if first["state"] != "active" || first["label"] != "Ship the goal plugin" {
		t.Fatalf("unexpected objective item: %#v", first)
	}
	if !stringsContains(items[1].(map[string]any)["label"].(string), "25%") {
		t.Fatalf("token progress missing: %#v", items[1])
	}
}

func stringsContains(value, needle string) bool {
	return len(value) >= len(needle) && (func() bool {
		for i := 0; i+len(needle) <= len(value); i++ {
			if value[i:i+len(needle)] == needle {
				return true
			}
		}
		return false
	})()
}

func TestDescribeHidesPanelWithoutGoal(t *testing.T) {
	result, err := callHandle(t, "ui.control", map[string]any{
		"action": map[string]any{"type": "describe", "context": map[string]any{}},
	})
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	doc := asMap(t, result)
	if panels := doc["sidebar"].([]any); len(panels) != 0 {
		t.Fatalf("expected no panel, got %#v", panels)
	}
}

func TestGoalCommandParsesEveryForm(t *testing.T) {
	cases := []struct {
		args string
		want map[string]any
	}{
		{"", map[string]any{"action": "get"}},
		{"status", map[string]any{"action": "get"}},
		{"Ship it", map[string]any{"action": "set", "objective": "Ship it"}},
		{"set Ship it", map[string]any{"action": "set", "objective": "Ship it"}},
		{"set --tokens 500 --turns 12 Ship it", map[string]any{"action": "set", "objective": "Ship it", "tokens": float64(500), "turns": float64(12)}},
		{"pause", map[string]any{"action": "pause"}},
		{"resume", map[string]any{"action": "resume"}},
		{"clear", map[string]any{"action": "clear"}},
		{"complete cargo test green", map[string]any{"action": "complete", "evidence": "cargo test green"}},
	}
	for _, tc := range cases {
		effect := asMap(t, commandEffect(tc.args))
		if effect["type"] != "goal_action" {
			t.Fatalf("%q: unexpected effect type %#v", tc.args, effect)
		}
		for key, want := range tc.want {
			if effect[key] != want {
				t.Fatalf("%q: %s = %#v, want %#v", tc.args, key, effect[key], want)
			}
		}
	}
	help := commandEffect("help")
	if help["type"] != "notify" {
		t.Fatalf("help should notify: %#v", help)
	}
}

func TestCommandActionReturnsGoalEffect(t *testing.T) {
	result, err := callHandle(t, "ui.action", map[string]any{
		"id": "automata-goal.command", "context": map[string]any{"args": "pause"},
	})
	if err != nil {
		t.Fatalf("action: %v", err)
	}
	doc := asMap(t, result)
	effects := doc["effects"].([]any)
	effect := effects[0].(map[string]any)
	if effect["type"] != "goal_action" || effect["action"] != "pause" {
		t.Fatalf("unexpected effect: %#v", effect)
	}
	if _, err := handle("ui.action", json.RawMessage(`{"id":"nope"}`)); err == nil {
		t.Fatal("unknown action must fail")
	} else if err == sdk.ErrUnknownMethod {
		t.Fatal("unexpected unknown method")
	}
}
