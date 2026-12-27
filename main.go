package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/Automata-Harness/automata-plugin-sdk"
)

func register() map[string]any {
	return map[string]any{
		"name":    "automata-goal",
		"version": "0.1.0",
		"panes": []map[string]any{
			{"id": "goal", "title": "Goal"},
		},
		"controls": []map[string]any{
			{"id": "goal", "label": "Session goal"},
		},
		"keybindings": []map[string]any{
			{
				"id": "automata-goal.command", "label": "Run /goal",
				"keys": []string{"/goal"}, "context": "global",
			},
		},
	}
}

func text(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		if typed == float64(int64(typed)) {
			return strconv.FormatInt(int64(typed), 10)
		}
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case nil:
		return ""
	default:
		return fmt.Sprint(typed)
	}
}

func number(value any) uint64 {
	switch typed := value.(type) {
	case float64:
		if typed < 0 {
			return 0
		}
		return uint64(typed)
	case string:
		parsed, _ := strconv.ParseUint(strings.TrimSpace(typed), 10, 64)
		return parsed
	default:
		return 0
	}
}

func clampPercent(used, budget uint64) int {
	if budget == 0 {
		return 0
	}
	if used >= budget {
		return 100
	}
	return int(used * 100 / budget)
}

func progressBar(percent int) string {
	const width = 10
	filled := percent * width / 100
	if filled > width {
		filled = width
	}
	return "[" + strings.Repeat("█", filled) + strings.Repeat("░", width-filled) + "]"
}

func shortObjective(objective string) string {
	line := strings.Join(strings.Fields(objective), " ")
	if len(line) > 44 {
		return line[:41] + "..."
	}
	return line
}

func statusState(status string) string {
	switch status {
	case "active":
		return "active"
	case "complete":
		return "done"
	case "paused":
		return "pending"
	case "budget_limited":
		return "blocked"
	default:
		return ""
	}
}

func statusLabel(status string) string {
	switch status {
	case "active":
		return "Active"
	case "complete":
		return "Complete"
	case "paused":
		return "Paused"
	case "budget_limited":
		return "Budget limited"
	default:
		return status
	}
}

func goalDetail(goal map[string]any, status string) map[string]any {
	objective := text(goal["objective"])
	tokensUsed := number(goal["tokens_used"])
	tokenBudget := number(goal["token_budget"])
	turnsUsed := number(goal["turns_used"])
	turnBudget := number(goal["turn_budget"])
	subtitle := fmt.Sprintf("%s · tokens %d/%d · turns %d/%d",
		statusLabel(status), tokensUsed, tokenBudget, turnsUsed, turnBudget)
	sections := []map[string]any{
		{"label": "Objective", "text": objective},
		{"label": "Budget", "text": fmt.Sprintf("tokens %d/%d (%d%%)\nturns %d/%d",
			tokensUsed, tokenBudget, clampPercent(tokensUsed, tokenBudget), turnsUsed, turnBudget)},
	}
	if evidence := text(goal["evidence"]); strings.TrimSpace(evidence) != "" {
		sections = append(sections, map[string]any{"label": "Evidence", "text": evidence})
	}
	return map[string]any{
		"title":    "Goal · " + statusLabel(status),
		"subtitle": subtitle,
		"sections": sections,
	}
}

func sidebarPanels(goal map[string]any) []map[string]any {
	if goal == nil || strings.TrimSpace(text(goal["objective"])) == "" {
		return []map[string]any{}
	}
	status := text(goal["status"])
	if status == "" {
		status = "active"
	}
	tokensUsed := number(goal["tokens_used"])
	tokenBudget := number(goal["token_budget"])
	turnsUsed := number(goal["turns_used"])
	turnBudget := number(goal["turn_budget"])
	objective := text(goal["objective"])
	detail := goalDetail(goal, status)
	items := []map[string]any{
		{
			"id":     "objective",
			"label":  shortObjective(objective),
			"state":  statusState(status),
			"detail": detail,
		},
		{
			"id":    "tokens",
			"label": fmt.Sprintf("Tokens %d/%d (%d%%) %s", tokensUsed, tokenBudget, clampPercent(tokensUsed, tokenBudget), progressBar(clampPercent(tokensUsed, tokenBudget))),
			"state": "",
		},
		{
			"id":    "turns",
			"label": fmt.Sprintf("Turns %d/%d", turnsUsed, turnBudget),
			"state": "",
		},
	}
	if evidence := text(goal["evidence"]); strings.TrimSpace(evidence) != "" {
		items = append(items, map[string]any{
			"id":    "evidence",
			"label": "Evidence: " + shortObjective(evidence),
			"state": "done",
		})
	}
	return []map[string]any{{
		"id": "goal", "title": "Goal", "plugin": "automata-goal", "items": items,
	}}
}

func describe(action map[string]any) map[string]any {
	doc := map[string]any{"version": 2, "label": "Session goal"}
	context, _ := action["context"].(map[string]any)
	goal, _ := context["goal"].(map[string]any)
	doc["sidebar"] = sidebarPanels(goal)
	if goal != nil && strings.TrimSpace(text(goal["objective"])) != "" {
		doc["status"] = text(goal["status"])
	}
	return doc
}

func parseBudgetFlag(fields []string, name string) (uint64, []string, bool) {
	if len(fields) >= 2 && fields[0] == name {
		value, err := strconv.ParseUint(fields[1], 10, 64)
		if err == nil {
			return value, fields[2:], true
		}
	}
	prefix := name + "="
	if len(fields) >= 1 && strings.HasPrefix(fields[0], prefix) {
		value, err := strconv.ParseUint(strings.TrimPrefix(fields[0], prefix), 10, 64)
		if err == nil {
			return value, fields[1:], true
		}
	}
	return 0, fields, false
}

func commandEffect(args string) map[string]any {
	trimmed := strings.TrimSpace(args)
	effect := map[string]any{"type": "goal_action"}
	switch {
	case trimmed == "" || trimmed == "status":
		effect["action"] = "get"
	case trimmed == "help":
		return map[string]any{
			"type": "notify",
			"text": "Usage: /goal <objective> | /goal set [--tokens N] [--turns N] <objective> | /goal pause | /goal resume | /goal complete <evidence> | /goal clear | /goal status",
		}
	case trimmed == "pause" || trimmed == "resume" || trimmed == "clear":
		effect["action"] = trimmed
	case strings.HasPrefix(trimmed, "complete "):
		effect["action"] = "complete"
		effect["evidence"] = strings.TrimSpace(strings.TrimPrefix(trimmed, "complete "))
	case trimmed == "complete":
		effect["action"] = "complete"
		effect["evidence"] = ""
	case strings.HasPrefix(trimmed, "set ") || trimmed == "set":
		rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "set"))
		fields := strings.Fields(rest)
		tokens, remaining, hasTokens := parseBudgetFlag(fields, "--tokens")
		turns, remaining, hasTurns := parseBudgetFlag(remaining, "--turns")
		if hasTokens {
			effect["tokens"] = tokens
		}
		if hasTurns {
			effect["turns"] = turns
		}
		effect["action"] = "set"
		effect["objective"] = strings.TrimSpace(strings.Join(remaining, " "))
	default:
		effect["action"] = "set"
		effect["objective"] = trimmed
	}
	return effect
}

func paneScene(pane string) (map[string]any, error) {
	if pane != "goal" {
		return nil, fmt.Errorf("unknown plugin pane %q", pane)
	}
	return map[string]any{
		"scene": map[string]any{
			"title": "Goal",
			"nodes": []map[string]any{{
				"id": "goal-pane", "role": "region", "name": "Session goal",
				"text":    "Use /goal <objective> to set a goal, /goal status to inspect it, /goal pause, /goal resume, /goal complete <evidence> or /goal clear.",
				"actions": []string{"click"}, "state": map[string]any{"visible": true},
			}},
		},
	}, nil
}

func handle(method string, raw json.RawMessage) (any, error) {
	switch method {
	case "plugin.register":
		return register(), nil
	case "ui.control":
		var params struct {
			Action map[string]any `json:"action"`
		}
		_ = json.Unmarshal(raw, &params)
		if params.Action == nil {
			return nil, errors.New("ui.control requires an action")
		}
		kind, _ := params.Action["type"].(string)
		if kind == "" || kind == "describe" {
			return describe(params.Action), nil
		}
		return nil, fmt.Errorf("unknown goal control action %q", kind)
	case "ui.pane":
		var params struct {
			Pane string `json:"pane"`
		}
		_ = json.Unmarshal(raw, &params)
		return paneScene(params.Pane)
	case "ui.action":
		var params struct {
			ID      string         `json:"id"`
			Context map[string]any `json:"context"`
		}
		_ = json.Unmarshal(raw, &params)
		if params.ID == "automata-goal.command" || params.ID == "goal.command" {
			args, _ := params.Context["args"].(string)
			return map[string]any{
				"ok":      true,
				"effects": []map[string]any{commandEffect(args)},
			}, nil
		}
		return nil, fmt.Errorf("unknown plugin action %q", params.ID)
	case "plugin.shutdown":
		return map[string]any{"bye": true}, nil
	default:
		return nil, sdk.ErrUnknownMethod
	}
}

func main() {
	if err := sdk.Serve(handle); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
