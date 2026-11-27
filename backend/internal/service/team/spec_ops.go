package team

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing/fstest"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/httpd/apierr"
	aoprocess "github.com/aoagents/agent-orchestrator/backend/internal/process"
	"github.com/aoagents/agent-orchestrator/backend/internal/service/team/spec"
)

// specOperations run in the daemon and never reach the Python runtime: they
// read no team state, only the submitted document and the project repository.
var specOperations = map[string]bool{"spec-lint": true, "spec-render": true}

type specArguments struct {
	// Document is a mission brief as JSON or YAML text.
	Document string `json:"document"`
	// Task selects one work order to lint or render.
	Task string `json:"task,omitempty"`
	// Base is the git revision whose tree paths are checked against; HEAD by default.
	Base string `json:"base,omitempty"`
}

type specLintResult struct {
	Base     string         `json:"base"`
	Blocking bool           `json:"blocking"`
	Findings []spec.Finding `json:"findings"`
}

type specRenderResult struct {
	Markdown string `json:"markdown"`
}

func (s *Service) specOperation(ctx context.Context, project domain.ProjectID, operation string, raw json.RawMessage) (json.RawMessage, error) {
	var args specArguments
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&args); err != nil {
		return nil, apierr.Invalid("INVALID_JSON", "Spec arguments are document, task and base", nil)
	}
	if strings.TrimSpace(args.Document) == "" {
		return nil, apierr.Invalid("TEAM_SPEC_REQUIRED", "A mission brief document is required", nil)
	}
	brief, err := spec.DecodeBrief(strings.NewReader(args.Document))
	if err != nil {
		return nil, apierr.Invalid("TEAM_SPEC_INVALID", err.Error(), nil)
	}
	if args.Task != "" {
		if _, ok := brief.Task(args.Task); !ok {
			return nil, apierr.Invalid("TEAM_SPEC_TASK_UNKNOWN", "The brief has no task "+args.Task, nil)
		}
	}
	if operation == "spec-render" {
		markdown := spec.RenderBrief(brief)
		if args.Task != "" {
			if markdown, err = spec.RenderWorkOrder(brief, args.Task); err != nil {
				return nil, apierr.Invalid("TEAM_SPEC_TASK_UNKNOWN", err.Error(), nil)
			}
		}
		return json.Marshal(specRenderResult{Markdown: markdown})
	}

	repo, err := s.projectPath(ctx, project)
	if err != nil {
		return nil, err
	}
	base, files, err := gitTree(ctx, repo, args.Base)
	if err != nil {
		return nil, err
	}
	opts := spec.LintOptions{Files: files}
	var findings []spec.Finding
	if args.Task != "" {
		order, _ := brief.Task(args.Task)
		findings = spec.LintWorkOrder(order, opts)
	} else {
		findings = spec.Lint(brief, opts)
	}
	if findings == nil {
		findings = []spec.Finding{}
	}
	return json.Marshal(specLintResult{Base: base, Blocking: spec.Blocking(findings), Findings: findings})
}

func (s *Service) projectPath(ctx context.Context, project domain.ProjectID) (string, error) {
	if s.projects == nil {
		return "", apierr.Unavailable("TEAM_PROJECT_UNAVAILABLE", "Projects are unavailable")
	}
	result, err := s.projects.Get(ctx, project)
	if err != nil {
		return "", err
	}
	if result.Project == nil || strings.TrimSpace(result.Project.Path) == "" {
		return "", apierr.NotFound("TEAM_PROJECT_NOT_FOUND", "Project has no repository path")
	}
	return result.Project.Path, nil
}

// gitTree lists the files of a revision without touching the working tree, so
// lint checks paths at the base commit and ignores uncommitted files.
func gitTree(ctx context.Context, repo, base string) (string, fstest.MapFS, error) {
	base = strings.TrimSpace(base)
	if base == "" {
		base = "HEAD"
	}
	if strings.HasPrefix(base, "-") || strings.ContainsAny(base, " \t\n") {
		return "", nil, apierr.Invalid("TEAM_SPEC_BASE_INVALID", "Base must be a git revision", nil)
	}
	sha, err := git(ctx, repo, "rev-parse", "--verify", "--end-of-options", base+"^{commit}")
	if err != nil {
		return "", nil, apierr.Invalid("TEAM_SPEC_BASE_INVALID", "Unknown base revision "+base, nil)
	}
	commit := strings.TrimSpace(string(sha))
	out, err := git(ctx, repo, "ls-tree", "-r", "-z", "--name-only", commit)
	if err != nil {
		return "", nil, apierr.InternalCause("TEAM_SPEC_TREE_FAILED", "Unable to list the base commit", err)
	}
	files := fstest.MapFS{}
	for _, name := range bytes.Split(out, []byte{0}) {
		if len(name) > 0 {
			files[string(name)] = &fstest.MapFile{}
		}
	}
	return commit, files, nil
}

func git(ctx context.Context, repo string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	argv := make([]string, 0, 8+len(args))
	argv = append(argv, "--no-pager", "--no-optional-locks", "-c", "core.hooksPath="+os.DevNull, "-c", "core.fsmonitor=false", "-C", repo)
	cmd := aoprocess.CommandContext(ctx, "git", append(argv, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=Never")
	cmd.WaitDelay = time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, errors.New(msg)
		}
		return nil, err
	}
	return out, nil
}
