package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTeamSpecLintSendsDocumentAndFailsWhenBlocking(t *testing.T) {
	file := filepath.Join(t.TempDir(), "brief.yaml")
	if err := os.WriteFile(file, []byte("goal: g\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, result string
		wantErr      bool
	}{
		{"clean", `{"base":"abc","blocking":false,"findings":[]}`, false},
		{"blocking", `{"base":"abc","blocking":true,"findings":[{"severity":"error","field":"goal","message":"is required"}]}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := setConfigEnv(t)
			srv, capture := teamServer(t, tc.result)
			writeRunFileFor(t, cfg, srv)
			out, _, err := executeCLI(t, Deps{ProcessAlive: func(int) bool { return true }},
				"team", "--project", "p", "spec", "lint", file, "--task", "t1", "--base", "main")
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tc.wantErr)
			}
			if tc.wantErr && ExitCode(err) != 1 {
				t.Fatalf("blocking lint exits 1, got %d", ExitCode(err))
			}
			var got struct {
				Operation string            `json:"operation"`
				Arguments map[string]string `json:"arguments"`
			}
			if err := json.Unmarshal([]byte(capture.body), &got); err != nil {
				t.Fatal(err)
			}
			if got.Operation != "spec-lint" || got.Arguments["document"] != "goal: g\n" || got.Arguments["task"] != "t1" || got.Arguments["base"] != "main" {
				t.Fatalf("posted %s", capture.body)
			}
			if !strings.Contains(out, `"blocking"`) {
				t.Fatalf("lint prints the findings: %q", out)
			}
		})
	}
}

func TestTeamSpecRenderPrintsMarkdownFromStdin(t *testing.T) {
	cfg := setConfigEnv(t)
	srv, capture := teamServer(t, `{"markdown":"# Work order: X\n"}`)
	writeRunFileFor(t, cfg, srv)
	out, _, err := executeCLI(t, Deps{In: strings.NewReader(`{"goal":"g"}`), ProcessAlive: func(int) bool { return true }},
		"team", "--project", "p", "spec", "render", "-", "--task", "x")
	if err != nil {
		t.Fatal(err)
	}
	if out != "# Work order: X\n" {
		t.Fatalf("render output = %q", out)
	}
	if !strings.Contains(capture.body, `"operation":"spec-render"`) || !strings.Contains(capture.body, `{\"goal\":\"g\"}`) {
		t.Fatalf("posted %s", capture.body)
	}
}

func TestTeamSpecRequiresFile(t *testing.T) {
	setConfigEnv(t)
	_, _, err := executeCLI(t, Deps{}, "team", "--project", "p", "spec", "lint")
	if err == nil || ExitCode(err) != 2 {
		t.Fatalf("missing file is a usage error, got %v exit=%d", err, ExitCode(err))
	}
}
