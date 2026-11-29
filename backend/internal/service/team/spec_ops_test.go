package team

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is required")
	}
	root := t.TempDir()
	for name, body := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"init", "-q"}, {"add", "."},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "init"},
	} {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return root
}

func specRequest(t *testing.T, operation string, args map[string]string) Request {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return Request{Operation: operation, Arguments: raw}
}

func exampleBrief(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("spec/testdata/token-auth.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSpecLintChecksPathsAtBaseCommit(t *testing.T) {
	repo := gitRepo(t, map[string]string{
		"internal/auth/middleware.go": "package auth",
		"internal/auth/token.go":      "package auth",
		"docs/adr/0007-token-auth.md": "# ADR",
	})
	// An uncommitted file does not count: lint reads the base commit's tree.
	if err := os.WriteFile(filepath.Join(repo, "untracked.go"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	service := New(t.TempDir(), projectFixture{repo}, nil, slog.Default())
	result, err := service.Execute(context.Background(), "project", specRequest(t, "spec-lint", map[string]string{"document": exampleBrief(t)}))
	if err != nil {
		t.Fatal(err)
	}
	var lint specLintResult
	if err := json.Unmarshal(result, &lint); err != nil {
		t.Fatal(err)
	}
	if lint.Blocking || len(lint.Findings) != 0 || len(lint.Base) != 40 {
		t.Fatalf("clean example: %s", result)
	}

	brief := strings.Replace(exampleBrief(t), "path: internal/auth/token.go", "path: untracked.go", 1)
	result, err = service.Execute(context.Background(), "project", specRequest(t, "spec-lint", map[string]string{"document": brief}))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(result, &lint); err != nil {
		t.Fatal(err)
	}
	if !lint.Blocking || len(lint.Findings) != 1 || lint.Findings[0].Field != "tasks[token-parser].read_first[1].path" {
		t.Fatalf("uncommitted read_first path must be reported: %s", result)
	}

	if _, err := service.Execute(context.Background(), "project", specRequest(t, "spec-lint", map[string]string{"document": exampleBrief(t), "base": "--output=x"})); err == nil {
		t.Fatal("option-like base revision accepted")
	}
	if _, err := service.Execute(context.Background(), "project", specRequest(t, "spec-lint", map[string]string{"document": exampleBrief(t), "base": "nope"})); err == nil {
		t.Fatal("unknown base revision accepted")
	}
}

func TestSpecRenderAndValidation(t *testing.T) {
	service := New(t.TempDir(), projectFixture{t.TempDir()}, nil, slog.Default())
	result, err := service.Execute(context.Background(), "project", specRequest(t, "spec-render", map[string]string{"document": exampleBrief(t), "task": "token-parser"}))
	if err != nil {
		t.Fatal(err)
	}
	var rendered specRenderResult
	if err := json.Unmarshal(result, &rendered); err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("spec/testdata/token-parser.md")
	if err != nil {
		t.Fatal(err)
	}
	if rendered.Markdown != string(want) {
		t.Fatalf("render differs from the golden order:\n%s", rendered.Markdown)
	}
	for name, args := range map[string]map[string]string{
		"empty document": {"document": " "},
		"unknown field":  {"document": "goal: g\nacceptance_criteria: []\n"},
		"unknown task":   {"document": exampleBrief(t), "task": "nope"},
	} {
		if _, err := service.Execute(context.Background(), "project", specRequest(t, "spec-render", args)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := service.Execute(context.Background(), "project", Request{Operation: "spec-render", Arguments: json.RawMessage(`{"document":"g","extra":1}`)}); err == nil {
		t.Error("unknown argument accepted")
	}
}
