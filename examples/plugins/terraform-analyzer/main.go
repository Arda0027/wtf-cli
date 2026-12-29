package main

import (
	"encoding/json"
	"io"
	"os"
	"strings"
)

type pluginInput struct {
	ProtocolVersion string `json:"protocol_version"`
	SanitizedText   string `json:"sanitized_text"`
}

type pluginOutput struct {
	Matched      bool     `json:"matched"`
	Category     string   `json:"category,omitempty"`
	Problem      string   `json:"problem,omitempty"`
	Cause        string   `json:"cause,omitempty"`
	Explanation  string   `json:"explanation,omitempty"`
	Solution     string   `json:"solution,omitempty"`
	Command      string   `json:"command,omitempty"`
	Alternatives []string `json:"alternatives,omitempty"`
	Confidence   string   `json:"confidence,omitempty"`
}

func main() {
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 256*1024))
	if err != nil {
		os.Exit(1)
	}
	var in pluginInput
	if err := json.Unmarshal(raw, &in); err != nil {
		os.Exit(1)
	}

	lower := strings.ToLower(in.SanitizedText)
	var out pluginOutput

	switch {
	case strings.Contains(lower, "error acquiring the state lock"):
		out = pluginOutput{
			Matched:     true,
			Category:    "terraform",
			Problem:     "Terraform state lock is currently held by another operation or stale lock.",
			Cause:       "Another apply/plan is running concurrently, or a previous CI job crashed without releasing the backend lock.",
			Explanation: "Remote state locking prevents concurrent writes from corrupting Terraform state.",
			Solution:    "Verify no CI pipeline or teammate is actively running Terraform before unlocking with the reported Lock ID.",
			Command:     "terraform plan -lock=false",
			Alternatives: []string{
				"After confirming no active run exists: `terraform force-unlock <LOCK_ID>`.",
			},
			Confidence: "High (94%)",
		}
	case strings.Contains(lower, "inconsistent dependency lock file") || strings.Contains(lower, "required_providers"):
		out = pluginOutput{
			Matched:     true,
			Category:    "terraform",
			Problem:     "Terraform provider plugins or `.terraform.lock.hcl` are missing or out of sync.",
			Cause:       "Providers were upgraded or the working directory has not been initialized.",
			Solution:    "Re-initialize providers and update the dependency lock file.",
			Command:     "terraform init -upgrade",
			Confidence:  "High (93%)",
		}
	default:
		out = pluginOutput{Matched: false}
	}

	_ = json.NewEncoder(os.Stdout).Encode(out)
}
