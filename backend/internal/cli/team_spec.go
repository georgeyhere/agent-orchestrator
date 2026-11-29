package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
)

// newTeamSpecCommand checks and renders mission briefs. The daemon decodes,
// lints and renders; the CLI only reads the file and reports the result.
func newTeamSpecCommand(c *commandContext, projectID *string) *cobra.Command {
	root := &cobra.Command{Use: "spec", Short: "Lint and render mission briefs and work orders"}

	var lintTask, base string
	lint := &cobra.Command{
		Use:   "lint FILE",
		Short: "Lint a mission brief (JSON or YAML, - for stdin) against the project repository",
		Long:  "Lint a mission brief before release. Paths are checked against the base commit (HEAD by default). Exits 1 when any finding blocks release.",
		Args:  usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			document, err := c.readSpecDocument(args[0])
			if err != nil {
				return err
			}
			arguments, err := json.Marshal(map[string]string{"document": document, "task": lintTask, "base": base})
			if err != nil {
				return err
			}
			result, err := c.teamResult(cmd, *projectID, "spec-lint", arguments)
			if err != nil {
				return err
			}
			if err := c.printTeamResult(result); err != nil {
				return err
			}
			var outcome struct {
				Blocking bool              `json:"blocking"`
				Findings []json.RawMessage `json:"findings"`
			}
			if err := json.Unmarshal(result, &outcome); err != nil {
				return err
			}
			if outcome.Blocking {
				return fmt.Errorf("brief has blocking lint findings")
			}
			return nil
		},
	}
	lint.Flags().StringVar(&lintTask, "task", "", "Lint only this work order")
	lint.Flags().StringVar(&base, "base", "", "Git revision to check paths against (default HEAD)")

	var renderTask string
	render := &cobra.Command{
		Use:   "render FILE",
		Short: "Render a mission brief, or one work order as the worker will read it",
		Args:  usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			document, err := c.readSpecDocument(args[0])
			if err != nil {
				return err
			}
			arguments, err := json.Marshal(map[string]string{"document": document, "task": renderTask})
			if err != nil {
				return err
			}
			result, err := c.teamResult(cmd, *projectID, "spec-render", arguments)
			if err != nil {
				return err
			}
			var rendered struct {
				Markdown string `json:"markdown"`
			}
			if err := json.Unmarshal(result, &rendered); err != nil {
				return err
			}
			_, err = io.WriteString(c.deps.Out, rendered.Markdown)
			return err
		},
	}
	render.Flags().StringVar(&renderTask, "task", "", "Render this work order instead of the whole brief")

	root.AddCommand(lint, render)
	return root
}

func (c *commandContext) readSpecDocument(file string) (string, error) {
	var data []byte
	var err error
	if file == "-" {
		data, err = io.ReadAll(c.deps.In)
	} else {
		data, err = os.ReadFile(file)
	}
	if err != nil {
		return "", err
	}
	return string(data), nil
}
