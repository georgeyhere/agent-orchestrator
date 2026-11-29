package gemini

import (
	"context"
	"encoding/json"
	"path/filepath"

	"github.com/aoagents/agent-orchestrator/backend/internal/adapters/agent/hooksjson"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

var hooks = hooksjson.Manager{
	Label: "gemini", CommandPrefix: "ao hooks gemini ", Timeout: 30000,
	Path: func(ws string) string { return filepath.Join(ws, ".gemini", "settings.json") },
	Managed: []hooksjson.HookSpec{
		{Event: "SessionStart", Command: "ao hooks gemini session-start"},
		{Event: "BeforeAgent", Command: "ao hooks gemini user-prompt-submit"},
		{Event: "AfterAgent", Command: "ao hooks gemini stop"},
		{Event: "Notification", Command: "ao hooks gemini notification"},
		{Event: "AfterTool", Command: "ao hooks gemini after-tool"},
	},
}

// teamHookCommandPrefix identifies the team mailbox hooks. The commands
// carry Gemini's own event names; `ao team hook` maps them onto the team
// boundaries (BeforeAgent is UserPromptSubmit, AfterTool is PostToolUse,
// AfterAgent is Stop) and answers in Gemini's hook output shape.
const teamHookCommandPrefix = "ao team hook "

// teamHooks is the mailbox set installed only for managed team sessions:
// SessionStart and BeforeAgent refresh role and memory instructions,
// AfterTool surfaces pending mail mid-turn, and AfterAgent holds the turn open
// with a retry while mail is pending. It is a separate Manager because
// uninstall and detection match on CommandPrefix.
var teamHooks = hooksjson.Manager{
	Label: "gemini team", CommandPrefix: teamHookCommandPrefix, Timeout: 30000,
	Path: hooks.Path,
	Managed: []hooksjson.HookSpec{
		{Event: "SessionStart", Command: teamHookCommandPrefix + "SessionStart"},
		{Event: "BeforeAgent", Command: teamHookCommandPrefix + "BeforeAgent"},
		{Event: "AfterTool", Command: teamHookCommandPrefix + "AfterTool"},
		{Event: "AfterAgent", Command: teamHookCommandPrefix + "AfterAgent"},
	},
}

// GetAgentHooks installs Gemini hooks. BeforeAgent receives AO's instructions through the native
// additionalContext response from ao hooks, preserving Gemini's system prompt.
// Managed team sessions (AO_TEAM_MANAGED=1) also receive the team mailbox
// hooks; install runs on spawn and restore without duplicating either set.
func (p *Plugin) GetAgentHooks(ctx context.Context, cfg ports.WorkspaceHookConfig) error {
	if err := hooks.Install(ctx, cfg.WorkspacePath); err != nil {
		return err
	}
	if cfg.Env["AO_TEAM_MANAGED"] != "1" {
		return nil
	}
	return teamHooks.Install(ctx, cfg.WorkspacePath)
}

// UninstallHooks removes only AO-managed hook entries.
func (p *Plugin) UninstallHooks(ctx context.Context, ws string) error {
	if err := hooks.Uninstall(ctx, ws); err != nil {
		return err
	}
	return teamHooks.Uninstall(ctx, ws)
}

// AreHooksInstalled reports whether any AO hook entry exists.
func (p *Plugin) AreHooksInstalled(ctx context.Context, ws string) (bool, error) {
	installed, err := hooks.AreInstalled(ctx, ws)
	if err != nil || installed {
		return installed, err
	}
	return teamHooks.AreInstalled(ctx, ws)
}

// DeriveActivityState translates native hook events into AO activity.
func DeriveActivityState(event string, payload []byte) (domain.ActivityState, bool) {
	switch event {
	case "session-start", "user-prompt-submit", "after-tool":
		return domain.ActivityActive, true
	case "stop":
		return domain.ActivityIdle, true
	case "notification":
		var input struct {
			Type string `json:"notification_type"`
		}
		if json.Unmarshal(payload, &input) == nil && input.Type == "ToolPermission" {
			return domain.ActivityWaitingInput, true
		}
	}
	return "", false
}
