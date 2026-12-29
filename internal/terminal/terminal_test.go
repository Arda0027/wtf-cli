package terminal

import (
	"bytes"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/wtf-cli/wtf-cli/internal/autopilot"
	"github.com/wtf-cli/wtf-cli/internal/doctor"
	"github.com/wtf-cli/wtf-cli/internal/security"
)

func TestRenderReportPlainCompactAndDetailed(t *testing.T) {
	var out, errBuf bytes.Buffer
	r := NewRenderer(&out, &errBuf)
	r.Color = false

	rep := Report{
		Problem:        "Port 8080 in use",
		Cause:          "Existing container listening",
		Explanation:    "Docker cannot bind the host port twice.",
		Solution:       "Stop existing container or use 8081.",
		Command:        "docker ps",
		Alternatives:   []string{"Use -p 8081:8080"},
		Risk:           security.RiskLow,
		Confidence:     "High (95%)",
		Classification: "docker / docker",
		Simulated:      true,
	}

	r.RenderReport(rep, "en")
	full := out.String()
	if !strings.Contains(full, "SIMULATED DEMO") || !strings.Contains(full, "EXPLANATION:") || !strings.Contains(full, "ALTERNATIVE SOLUTIONS:") {
		t.Fatalf("expected full detailed sections in output:\n%s", full)
	}

	out.Reset()
	r.Compact = true
	r.RenderReport(rep, "en")
	compact := out.String()
	if strings.Contains(compact, "EXPLANATION:") || strings.Contains(compact, "ALTERNATIVE SOLUTIONS:") {
		t.Fatalf("did not expect detailed sections in compact mode:\n%s", compact)
	}
	if !strings.Contains(compact, "Port 8080 in use") || !strings.Contains(compact, "docker ps") {
		t.Fatalf("expected problem and command in compact mode:\n%s", compact)
	}

	// Verify styled Lipgloss output emits rounded border and ANSI sequences
	out.Reset()
	r.Color = true
	r.Compact = false
	r.RenderReport(rep, "en")
	styled := out.String()
	if !strings.Contains(styled, "╭") || !strings.Contains(styled, "\x1b[") {
		t.Fatalf("expected Lipgloss rounded border and ANSI styling, got:\n%s", styled)
	}
}

func TestRenderDoctorAndMarkdown(t *testing.T) {
	var out, errBuf bytes.Buffer
	r := NewRenderer(&out, &errBuf)
	r.Color = false

	r.RenderDoctor(doctor.Report{
		Checks: []doctor.Check{
			{Section: "AI Engine", Name: "Local Ollama", Status: doctor.StatusOK, Detail: "ready"},
		},
	}, "en")
	if !strings.Contains(out.String(), "[OK]") || !strings.Contains(out.String(), "Local Ollama") {
		t.Fatalf("unexpected doctor render:\n%s", out.String())
	}

	md := FormatMarkdownReport(Report{
		Problem: "Build failed",
		Command: "go test ./...",
		Risk:    security.RiskLow,
	})
	if !strings.Contains(md, "# WTF-CLI Diagnostic Report") || !strings.Contains(md, "go test ./...") {
		t.Fatalf("unexpected markdown export:\n%s", md)
	}
}

func TestConfirmCloudAndTUIModels(t *testing.T) {
	var out bytes.Buffer
	if !ConfirmCloud(strings.NewReader("y\n"), &out, "https://api.openai.com/v1", "gpt-4o-mini", 1, "clean log", "en") {
		t.Fatal("expected true for y confirmation")
	}
	out.Reset()
	if ConfirmCloud(strings.NewReader("n\n"), &out, "https://api.openai.com/v1", "gpt-4o-mini", 0, "clean log", "en") {
		t.Fatal("expected false for n confirmation")
	}

	// Verify Bubble Tea model transitions
	cm := confirmModel{step: autopilot.PlanStep{Index: 1, Title: "Test", Command: "echo hi"}}
	next, _ := cm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	if next.(confirmModel).act != autopilot.ActionExecute {
		t.Fatalf("expected ActionExecute on 'y' key")
	}

	mp := modelPicker{models: []string{"qwen2.5-coder:7b", "llama3.2:latest"}}
	mpNext, _ := mp.Update(tea.KeyMsg{Type: tea.KeyDown})
	mpChosen, _ := mpNext.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if mpChosen.(modelPicker).chosen != "llama3.2:latest" {
		t.Fatalf("expected llama3.2:latest, got %q", mpChosen.(modelPicker).chosen)
	}
}
