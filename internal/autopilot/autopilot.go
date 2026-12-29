package autopilot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/wtf-cli/wtf-cli/internal/analyzer"
	"github.com/wtf-cli/wtf-cli/internal/privacy"
	"github.com/wtf-cli/wtf-cli/internal/security"
)

// Action represents the user's explicit interactive choice for a repair step.
type Action int

const (
	ActionSkip Action = iota
	ActionExecute
	ActionCopy
	ActionRollback
	ActionAbort
)

// VerificationStatus describes whether a fix was honestly verified.
type VerificationStatus string

const (
	VerifyPending    VerificationStatus = "unverified"
	VerifyPassed     VerificationStatus = "verified_fixed"
	VerifyFailed     VerificationStatus = "verification_failed"
	VerifyRolledBack VerificationStatus = "rolled_back"
)

// PlanStep is one bounded operation in a guided repair plan.
type PlanStep struct {
	Index       int
	Title       string
	Command     string
	Explanation string
	VerifyCmd   string
	RollbackCmd string
	Assessment  security.Assessment
	Status      VerificationStatus
	Output      string
	VerifyOut   string
	ErrorMsg    string
}

// Session captures the state of an 8-stage WTF Autopilot troubleshooting run.
type Session struct {
	SanitizedInput    string
	RedactedCount     int
	Diagnosis         analyzer.Diagnosis
	LikelyCauses      []string
	Plan              []PlanStep
	CompletedSteps    int
	VerifiedSteps     int
	RemainingProblems []string
	Aborted           bool
}

// ConfirmFunc asks the user for explicit per-step permission before any execution.
type ConfirmFunc func(ctx context.Context, step PlanStep) (Action, error)

// BuildSession constructs a repair plan from sanitized input and deterministic/AI diagnosis.
func BuildSession(rawInput string, diag analyzer.Diagnosis, aiCause, aiSolution, aiCmd string, aiAlts []string) *Session {
	san := privacy.Sanitize(rawInput)
	s := &Session{
		SanitizedInput: san.Sanitized,
		RedactedCount:  san.RedactedCount,
		Diagnosis:      diag,
	}

	if diag.RootCause != "" {
		s.LikelyCauses = append(s.LikelyCauses, diag.RootCause)
	}
	if aiCause != "" && !strings.EqualFold(strings.TrimSpace(aiCause), strings.TrimSpace(diag.RootCause)) {
		s.LikelyCauses = append(s.LikelyCauses, aiCause)
	}
	if len(s.LikelyCauses) == 0 {
		s.LikelyCauses = append(s.LikelyCauses, "Insufficient deterministic match; review command output and environment.")
	}

	seenCmd := make(map[string]bool)
	addStep := func(title, cmd, expl, verifyCmd, rollbackCmd string) {
		cmd = strings.TrimSpace(cmd)
		if cmd == "" || seenCmd[cmd] {
			return
		}
		seenCmd[cmd] = true
		s.Plan = append(s.Plan, PlanStep{
			Index:       len(s.Plan) + 1,
			Title:       title,
			Command:     cmd,
			Explanation: expl,
			VerifyCmd:   strings.TrimSpace(verifyCmd),
			RollbackCmd: strings.TrimSpace(rollbackCmd),
			Assessment:  security.EvaluateCommand(cmd),
			Status:      VerifyPending,
		})
	}

	for _, st := range diag.Steps {
		addStep(st.Title, st.Command, st.Explanation, st.VerifyCmd, st.RollbackCmd)
	}
	if aiCmd != "" {
		expl := aiSolution
		if expl == "" {
			expl = "AI-recommended remediation step"
		}
		addStep("AI-recommended fix", aiCmd, expl, diag.VerifyCmd, "")
	}
	for i, alt := range aiAlts {
		if strings.HasPrefix(alt, "`") && strings.HasSuffix(alt, "`") && len(alt) > 2 {
			addStep(fmt.Sprintf("Alternative step %d", i+1), strings.Trim(alt, "`"), "Alternative diagnostic or remediation command", "", "")
		}
	}

	return s
}

// Run executes the interactive Autopilot workflow:
// present step -> request confirmation -> execute bounded -> verify -> handle rollback/remaining issues.
func (s *Session) Run(ctx context.Context, workDir string, confirm ConfirmFunc) error {
	if confirm == nil {
		return fmt.Errorf("interactive confirmation handler is required")
	}

	for i := range s.Plan {
		if ctx.Err() != nil {
			s.Aborted = true
			s.RemainingProblems = append(s.RemainingProblems, "Troubleshooting cancelled before completing all steps.")
			return ctx.Err()
		}

		step := &s.Plan[i]
		action, err := confirm(ctx, *step)
		if err != nil {
			s.Aborted = true
			return err
		}

		switch action {
		case ActionAbort:
			s.Aborted = true
			s.RemainingProblems = append(s.RemainingProblems, fmt.Sprintf("Aborted at step %d (%s); no further actions taken.", step.Index, step.Title))
			return nil

		case ActionSkip:
			s.RemainingProblems = append(s.RemainingProblems, fmt.Sprintf("Step %d (%s) was skipped; issue remains unverified.", step.Index, step.Title))
			continue

		case ActionCopy:
			if cerr := security.CopyToClipboard(step.Command); cerr != nil {
				step.ErrorMsg = cerr.Error()
			}
			s.RemainingProblems = append(s.RemainingProblems, fmt.Sprintf("Step %d (%s) copied to clipboard only (not executed or verified).", step.Index, step.Title))
			continue

		case ActionRollback:
			if step.RollbackCmd == "" {
				s.RemainingProblems = append(s.RemainingProblems, fmt.Sprintf("No automatic rollback defined for step %d.", step.Index))
				continue
			}
			res, rerr := security.ExecuteBounded(ctx, step.RollbackCmd, workDir, 30*time.Second, true)
			step.Output = res.Output
			if rerr != nil {
				step.ErrorMsg = rerr.Error()
				s.RemainingProblems = append(s.RemainingProblems, fmt.Sprintf("Rollback failed for step %d: %v", step.Index, rerr))
			} else {
				step.Status = VerifyRolledBack
			}
			continue

		case ActionExecute:
			res, execErr := security.ExecuteBounded(ctx, step.Command, workDir, 45*time.Second, true)
			step.Output = res.Output
			s.CompletedSteps++
			if execErr != nil {
				step.Status = VerifyFailed
				step.ErrorMsg = execErr.Error()
				s.RemainingProblems = append(s.RemainingProblems, fmt.Sprintf("Step %d failed (exit %d): %s", step.Index, res.ExitCode, strings.TrimSpace(step.ErrorMsg)))
				continue
			}

			// Bounded verification before ever claiming the fix succeeded
			if step.VerifyCmd == "" {
				step.Status = VerifyPending
				s.RemainingProblems = append(s.RemainingProblems, fmt.Sprintf("Step %d ran, but no automated verification check was available; verify manually.", step.Index))
				continue
			}

			vres, verr := security.ExecuteBounded(ctx, step.VerifyCmd, workDir, 30*time.Second, true)
			step.VerifyOut = vres.Output
			if verr != nil {
				step.Status = VerifyFailed
				step.ErrorMsg = verr.Error()
				s.RemainingProblems = append(s.RemainingProblems, fmt.Sprintf("Verification check `%s` failed after step %d; problem may persist.", step.VerifyCmd, step.Index))
			} else {
				step.Status = VerifyPassed
				s.VerifiedSteps++
			}
		}
	}

	return nil
}
