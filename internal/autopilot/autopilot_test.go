package autopilot

import (
	"context"
	"strings"
	"testing"

	"github.com/wtf-cli/wtf-cli/internal/analyzer"
)

func TestAutopilotRequiresConfirmHandler(t *testing.T) {
	sess := BuildSession("err", analyzer.Diagnosis{}, "", "", "echo ok", nil)
	if err := sess.Run(context.Background(), "", nil); err == nil {
		t.Fatal("expected error when confirm handler is nil")
	}
}

func TestAutopilotExecuteAndVerifyPassed(t *testing.T) {
	diag := analyzer.Diagnosis{
		Matched: true,
		Steps: []analyzer.Step{
			{
				Title:       "Check Go version",
				Command:     "go version",
				Explanation: "Verify Go toolchain responds cleanly.",
				VerifyCmd:   "go env GOVERSION",
			},
		},
	}

	sess := BuildSession("go build failed", diag, "", "", "", nil)
	err := sess.Run(context.Background(), "", func(ctx context.Context, step PlanStep) (Action, error) {
		return ActionExecute, nil
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if sess.CompletedSteps != 1 || sess.VerifiedSteps != 1 {
		t.Fatalf("expected 1 completed and 1 verified step, got completed=%d verified=%d", sess.CompletedSteps, sess.VerifiedSteps)
	}
	if sess.Plan[0].Status != VerifyPassed {
		t.Fatalf("expected VerifyPassed, got %s", sess.Plan[0].Status)
	}
}

func TestAutopilotUnverifiedWhenVerifyMissing(t *testing.T) {
	sess := BuildSession("err", analyzer.Diagnosis{}, "", "", "go version", nil)
	err := sess.Run(context.Background(), "", func(ctx context.Context, step PlanStep) (Action, error) {
		return ActionExecute, nil
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if sess.Plan[0].Status != VerifyPending {
		t.Fatalf("expected VerifyPending without verify cmd, got %s", sess.Plan[0].Status)
	}
	if sess.VerifiedSteps != 0 {
		t.Fatalf("must never report verified without verification check, got %d", sess.VerifiedSteps)
	}
}

func TestAutopilotSkipAndAbort(t *testing.T) {
	diag := analyzer.Diagnosis{
		Steps: []analyzer.Step{
			{Title: "Step 1", Command: "echo 1"},
			{Title: "Step 2", Command: "echo 2"},
		},
	}
	sess := BuildSession("err", diag, "", "", "", nil)

	calls := 0
	err := sess.Run(context.Background(), "", func(ctx context.Context, step PlanStep) (Action, error) {
		calls++
		if calls == 1 {
			return ActionSkip, nil
		}
		return ActionAbort, nil
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if !sess.Aborted || sess.CompletedSteps != 0 {
		t.Fatalf("expected abort with 0 executions, got aborted=%v completed=%d", sess.Aborted, sess.CompletedSteps)
	}
	if len(sess.RemainingProblems) < 2 || !strings.Contains(sess.RemainingProblems[0], "skipped") {
		t.Fatalf("expected remaining problems recorded, got %v", sess.RemainingProblems)
	}
}
