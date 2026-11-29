package gemini

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/adapters/agent/hooksjson"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func readGeminiHooks(t *testing.T, workspace string) (map[string][]hooksjson.MatcherGroup, map[string]json.RawMessage) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(workspace, ".gemini", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]json.RawMessage
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	var groups map[string][]hooksjson.MatcherGroup
	if err := json.Unmarshal(config["hooks"], &groups); err != nil {
		t.Fatal(err)
	}
	return groups, config
}

func commandsFor(groups []hooksjson.MatcherGroup) map[string]int {
	commands := map[string]int{}
	for _, group := range groups {
		for _, hook := range group.Hooks {
			commands[hook.Command]++
		}
	}
	return commands
}

// Managed team sessions receive the mailbox hooks under Gemini's own events,
// beside the activity hooks and the user's own entries. Install runs on spawn
// and restore, so a second install must not duplicate either set.
func TestTeamHooksInstallMailboxBoundariesWhenManaged(t *testing.T) {
	p := New()
	workspace := t.TempDir()
	settings := filepath.Join(workspace, ".gemini", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	existing := `{"model":{"name":"gemini-3-pro"},"hooks":{"AfterAgent":[{"hooks":[{"type":"command","command":"my own hook","timeout":5}]}]}}`
	if err := os.WriteFile(settings, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := ports.WorkspaceHookConfig{WorkspacePath: workspace, Env: map[string]string{"AO_TEAM_MANAGED": "1"}}
	for range 2 {
		if err := p.GetAgentHooks(context.Background(), cfg); err != nil {
			t.Fatal(err)
		}
	}
	groups, config := readGeminiHooks(t, workspace)
	var model struct{ Name string }
	if json.Unmarshal(config["model"], &model) != nil || model.Name != "gemini-3-pro" {
		t.Fatalf("unrelated settings changed: %s", config["model"])
	}
	want := map[string]string{
		"SessionStart": "ao team hook SessionStart",
		"BeforeAgent":  "ao team hook BeforeAgent",
		"AfterTool":    "ao team hook AfterTool",
		"AfterAgent":   "ao team hook AfterAgent",
	}
	for event, command := range want {
		if got := commandsFor(groups[event])[command]; got != 1 {
			t.Fatalf("%s has %d copies of %q; groups %+v", event, got, command, groups[event])
		}
	}
	after := commandsFor(groups["AfterAgent"])
	if after["my own hook"] != 1 || after["ao hooks gemini stop"] != 1 {
		t.Fatalf("AfterAgent lost the user or activity hook: %v", after)
	}

	if err := p.UninstallHooks(context.Background(), workspace); err != nil {
		t.Fatal(err)
	}
	groups, _ = readGeminiHooks(t, workspace)
	for event, list := range groups {
		for command := range commandsFor(list) {
			if command != "my own hook" {
				t.Fatalf("uninstall left %q under %s", command, event)
			}
		}
	}
	if installed, err := p.AreHooksInstalled(context.Background(), workspace); err != nil || installed {
		t.Fatalf("AreHooksInstalled after uninstall = %v, %v", installed, err)
	}
}

// Sessions outside a project team get only the activity hooks.
func TestTeamHooksSkippedWhenUnmanaged(t *testing.T) {
	workspace := t.TempDir()
	if err := New().GetAgentHooks(context.Background(), ports.WorkspaceHookConfig{WorkspacePath: workspace}); err != nil {
		t.Fatal(err)
	}
	groups, _ := readGeminiHooks(t, workspace)
	for event, list := range groups {
		for command := range commandsFor(list) {
			if len(command) >= len(teamHookCommandPrefix) && command[:len(teamHookCommandPrefix)] == teamHookCommandPrefix {
				t.Fatalf("unmanaged session received team hook %q under %s", command, event)
			}
		}
	}
}

// Detection sees a workspace that holds only the team set.
func TestAreHooksInstalledSeesTeamHooks(t *testing.T) {
	workspace := t.TempDir()
	if err := teamHooks.Install(context.Background(), workspace); err != nil {
		t.Fatal(err)
	}
	if installed, err := New().AreHooksInstalled(context.Background(), workspace); err != nil || !installed {
		t.Fatalf("AreHooksInstalled = %v, %v", installed, err)
	}
}
