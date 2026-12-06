// Package followupassistant embeds the versioned definition of the bounded
// follow-up assistant (RDV2-WS-P04). The definition is pinned per execution
// at acceptance and never hot-reloaded for an execution in progress.
package followupassistant

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed definition.json
var definitionJSON []byte

//go:embed prompt.md
var promptText string

// Definition is the decoded agent definition.
type Definition struct {
	ID            string   `json:"id"`
	Version       int      `json:"version"`
	PromptVersion string   `json:"promptVersion"`
	ModelMode     string   `json:"modelMode"`
	Provider      string   `json:"provider"`
	Workflow      string   `json:"workflow"`
	AllowedTools  []string `json:"allowedTools"`
	Limits        struct {
		MaxInstructionCodePoints   int `json:"maxInstructionCodePoints"`
		MaxModelAttempts           int `json:"maxModelAttempts"`
		MaxToolAttempts            int `json:"maxToolAttempts"`
		MaxSteps                   int `json:"maxSteps"`
		MaxOutputTokensPerCall     int `json:"maxOutputTokensPerCall"`
		ModelCallTimeoutSeconds    int `json:"modelCallTimeoutSeconds"`
		PreparationDeadlineSeconds int `json:"preparationDeadlineSeconds"`
		ApprovalDeadlineSeconds    int `json:"approvalDeadlineSeconds"`
	} `json:"limits"`
}

// Ref is the pinned identity recorded with each execution, e.g. followup-assistant@1.
func (d Definition) Ref() string { return fmt.Sprintf("%s@%d", d.ID, d.Version) }

// Prompt returns the versioned prompt text.
func Prompt() string { return promptText }

// Load decodes the embedded definition.
func Load() (Definition, error) {
	var d Definition
	if err := json.Unmarshal(definitionJSON, &d); err != nil {
		return Definition{}, fmt.Errorf("followup-assistant definition: %w", err)
	}
	if d.ID == "" || d.Version < 1 || d.ModelMode != "mock" || len(d.AllowedTools) != 1 || d.AllowedTools[0] != "contacts.read" {
		return Definition{}, fmt.Errorf("followup-assistant definition: unexpected shape")
	}
	return d, nil
}
