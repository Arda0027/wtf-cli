package terminal

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/wtf-cli/wtf-cli/internal/autopilot"
	"github.com/wtf-cli/wtf-cli/internal/i18n"
	"github.com/wtf-cli/wtf-cli/internal/security"
)

// ConfirmCloud prompts the user before sending sanitized data to a cloud API.
// Returns true only on explicit "y" or "yes".
func ConfirmCloud(in io.Reader, out io.Writer, endpoint, model string, redacted int, preview, lang string) bool {
	var closeTTY func()
	if in == nil {
		tty, closer := openInteractiveInput()
		closeTTY = closer
		if tty == nil {
			return false
		}
		in = tty
	}
	if closeTTY != nil {
		defer closeTTY()
	}
	if out == nil {
		out = os.Stderr
	}
	b := i18n.Get(lang)
	fmt.Fprintf(out, "\n%s\n", fmt.Sprintf(b.CloudWarning, endpoint))
	if model != "" {
		fmt.Fprintf(out, "Model: %s\n", model)
	}
	fmt.Fprintf(out, "Privacy Shield redacted secrets: %d\n", redacted)
	if preview != "" {
		fmt.Fprintf(out, "--- Payload Preview (Sanitized) ---\n%s\n-----------------------------------\n", preview)
	}
	fmt.Fprint(out, b.ConfirmCloud)

	reader := bufio.NewReader(in)
	line, _ := reader.ReadString('\n')
	ans := strings.ToLower(strings.TrimSpace(line))
	return ans == "y" || ans == "yes"
}

// PromptStepConfirmation asks the user interactively how to proceed on an Autopilot or Fix step.
// Supports accessible plain prompts or Bubble Tea key selector on interactive TTYs.
func PromptStepConfirmation(ctx context.Context, r *Renderer, step autopilot.PlanStep, lang string) (autopilot.Action, error) {
	ttyIn, closeTTY := openInteractiveInput()
	if ttyIn == nil {
		return autopilot.ActionSkip, fmt.Errorf("no interactive terminal available for confirmation; command was not executed")
	}
	defer closeTTY()

	if !isTerminalFile(r.Err) || r.Accessible || !r.Color {
		return promptStepPlain(ttyIn, r.Err, step, lang)
	}

	m := confirmModel{
		step: step,
		lang: lang,
		act:  autopilot.ActionSkip,
	}
	p := tea.NewProgram(m, tea.WithInput(ttyIn), tea.WithOutput(r.Err))
	finalModel, err := p.Run()
	if err != nil {
		return promptStepPlain(ttyIn, r.Err, step, lang)
	}
	res := finalModel.(confirmModel)
	if ctx.Err() != nil {
		return autopilot.ActionAbort, ctx.Err()
	}
	return res.act, nil
}

func promptStepPlain(in io.Reader, out io.Writer, step autopilot.PlanStep, lang string) (autopilot.Action, error) {
	fmt.Fprintf(out, "\n[Step %d] %s\n", step.Index, step.Title)
	if step.Explanation != "" {
		fmt.Fprintf(out, "  Explanation: %s\n", step.Explanation)
	}
	fmt.Fprintf(out, "  Command:     %s\n", step.Command)
	fmt.Fprintf(out, "  Risk Level:  %s\n", step.Assessment.Risk)
	for _, w := range step.Assessment.Warnings {
		fmt.Fprintf(out, "  WARNING:     %s\n", w)
	}
	if step.VerifyCmd != "" {
		fmt.Fprintf(out, "  Verify With: %s\n", step.VerifyCmd)
	}
	if step.RollbackCmd != "" {
		fmt.Fprintf(out, "  Rollback:    %s\n", step.RollbackCmd)
	}
	_ = lang
	fmt.Fprint(out, "Action? [y] Execute / [c] Copy / [s] Skip / [r] Rollback / [q] Abort (default: Skip): ")

	reader := bufio.NewReader(in)
	line, err := reader.ReadString('\n')
	if err != nil && len(line) == 0 {
		return autopilot.ActionSkip, nil
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return autopilot.ActionExecute, nil
	case "c", "copy":
		return autopilot.ActionCopy, nil
	case "r", "rollback":
		return autopilot.ActionRollback, nil
	case "q", "abort", "n", "no":
		return autopilot.ActionAbort, nil
	default:
		return autopilot.ActionSkip, nil
	}
}

type confirmModel struct {
	step    autopilot.PlanStep
	lang    string
	cursor  int
	act     autopilot.Action
	decided bool
}

var confirmChoices = []struct {
	key   string
	label string
	act   autopilot.Action
}{
	{"s", "Skip (do not execute)", autopilot.ActionSkip},
	{"y", "Execute command (verified)", autopilot.ActionExecute},
	{"c", "Copy command to clipboard", autopilot.ActionCopy},
	{"r", "Run rollback command", autopilot.ActionRollback},
	{"q", "Abort Autopilot", autopilot.ActionAbort},
}

func (m confirmModel) Init() tea.Cmd { return nil }

func (m confirmModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q", "esc":
			m.act = autopilot.ActionAbort
			m.decided = true
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(confirmChoices)-1 {
				m.cursor++
			}
		case "enter":
			m.act = confirmChoices[m.cursor].act
			m.decided = true
			return m, tea.Quit
		case "y":
			m.act = autopilot.ActionExecute
			m.decided = true
			return m, tea.Quit
		case "c":
			m.act = autopilot.ActionCopy
			m.decided = true
			return m, tea.Quit
		case "s":
			m.act = autopilot.ActionSkip
			m.decided = true
			return m, tea.Quit
		case "r":
			m.act = autopilot.ActionRollback
			m.decided = true
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m confirmModel) View() string {
	hdrStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86"))
	cmdStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("229"))
	warnStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("208"))
	riskColor := "42"
	if m.step.Assessment.Risk == security.RiskMedium {
		riskColor = "214"
	} else if m.step.Assessment.Risk == security.RiskHigh {
		riskColor = "196"
	}
	riskBadge := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(riskColor)).Render(string(m.step.Assessment.Risk))

	var sb strings.Builder
	sb.WriteString(hdrStyle.Render(fmt.Sprintf("Step %d: %s", m.step.Index, m.step.Title)) + "\n")
	if m.step.Explanation != "" {
		sb.WriteString(m.step.Explanation + "\n")
	}
	sb.WriteString("Command: " + cmdStyle.Render(m.step.Command) + "  Risk: " + riskBadge + "\n")
	for _, w := range m.step.Assessment.Warnings {
		sb.WriteString(warnStyle.Render("⚠ "+w) + "\n")
	}
	if m.step.VerifyCmd != "" {
		sb.WriteString("Verify:  " + m.step.VerifyCmd + "\n")
	}
	sb.WriteString("\n")
	for i, ch := range confirmChoices {
		if ch.act == autopilot.ActionRollback && m.step.RollbackCmd == "" {
			continue
		}
		prefix := "  "
		if i == m.cursor {
			prefix = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39")).Render("▸ ")
		}
		sb.WriteString(fmt.Sprintf("%s[%s] %s\n", prefix, ch.key, ch.label))
	}
	return sb.String()
}

// RunModelSelector lets an interactive user pick an installed model with Bubble Tea.
func RunModelSelector(models []string, current string, out io.Writer) (string, error) {
	if len(models) == 0 {
		return "", fmt.Errorf("no models available")
	}
	cursor := 0
	for i, m := range models {
		if m == current {
			cursor = i
			break
		}
	}
	p := tea.NewProgram(modelPicker{models: models, current: current, cursor: cursor}, tea.WithOutput(out))
	finalModel, err := p.Run()
	if err != nil {
		return "", err
	}
	res := finalModel.(modelPicker)
	if res.cancelled {
		return "", nil
	}
	return res.chosen, nil
}

type modelPicker struct {
	models    []string
	current   string
	cursor    int
	chosen    string
	cancelled bool
}

func (m modelPicker) Init() tea.Cmd { return nil }

func (m modelPicker) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc", "q":
			m.cancelled = true
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.models)-1 {
				m.cursor++
			}
		case "enter":
			m.chosen = m.models[m.cursor]
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m modelPicker) View() string {
	title := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86")).Render("Select Active AI Model")
	var sb strings.Builder
	sb.WriteString(title + "\n\n")
	for i, name := range m.models {
		prefix := "  "
		if i == m.cursor {
			prefix = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39")).Render("▸ ")
		}
		mark := ""
		if name == m.current {
			mark = " (active)"
		}
		sb.WriteString(fmt.Sprintf("%s%s%s\n", prefix, name, mark))
	}
	sb.WriteString("\nEnter to select • Esc to cancel\n")
	return sb.String()
}

// RunDemoSelector lets an interactive user choose a WTF Playground demo scenario via Bubble Tea.
func RunDemoSelector(topics []string, out io.Writer) (string, error) {
	if len(topics) == 0 {
		return "", fmt.Errorf("no demo topics available")
	}
	p := tea.NewProgram(demoPicker{topics: topics}, tea.WithOutput(out))
	finalModel, err := p.Run()
	if err != nil {
		return "", err
	}
	res := finalModel.(demoPicker)
	if res.cancelled {
		return "", nil
	}
	return res.chosen, nil
}

type demoPicker struct {
	topics    []string
	cursor    int
	chosen    string
	cancelled bool
}

func (m demoPicker) Init() tea.Cmd { return nil }

func (m demoPicker) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc", "q":
			m.cancelled = true
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.topics)-1 {
				m.cursor++
			}
		case "enter":
			m.chosen = m.topics[m.cursor]
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m demoPicker) View() string {
	title := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("213")).Render("WTF Playground — Select a Simulated Error Demo")
	var sb strings.Builder
	sb.WriteString(title + "\n\n")
	for i, name := range m.topics {
		prefix := "  "
		if i == m.cursor {
			prefix = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39")).Render("▸ ")
		}
		sb.WriteString(fmt.Sprintf("%s%s\n", prefix, name))
	}
	sb.WriteString("\nEnter to run offline demo • Esc to cancel\n")
	return sb.String()
}
