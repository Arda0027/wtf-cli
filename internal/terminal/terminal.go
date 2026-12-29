package terminal

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/term"
	"github.com/muesli/termenv"
	"github.com/wtf-cli/wtf-cli/internal/doctor"
	"github.com/wtf-cli/wtf-cli/internal/i18n"
	"github.com/wtf-cli/wtf-cli/internal/security"
)

// Report represents a structured analysis output to render to the terminal.
type Report struct {
	Problem        string
	Cause          string
	Explanation    string
	Solution       string
	Command        string
	Alternatives   []string
	Risk           security.RiskLevel
	Warnings       []string
	Confidence     string
	Assumptions    string
	ProviderInfo   string
	Classification string
	Verification   string
	Simulated      bool
}

// Renderer handles styled or plain terminal output, respecting NO_COLOR, width,
// compact mode, accessibility mode, and TTY state.
type Renderer struct {
	Out        io.Writer
	Err        io.Writer
	Color      bool
	IsTTY      bool
	Width      int
	Compact    bool
	Accessible bool
}

// NewRenderer creates a Renderer configured for the current terminal environment.
func NewRenderer(out, err io.Writer) *Renderer {
	if out == nil {
		out = os.Stdout
	}
	if err == nil {
		err = os.Stderr
	}
	tty := isTerminalFile(out)
	noColor := os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb"
	forceColor := os.Getenv("FORCE_COLOR") != "" && os.Getenv("FORCE_COLOR") != "0"
	colorEnabled := (tty || forceColor) && !noColor
	width := detectWidth(out)
	return &Renderer{
		Out:   out,
		Err:   err,
		Color: colorEnabled,
		IsTTY: tty,
		Width: width,
	}
}

func detectWidth(w io.Writer) int {
	if f, ok := w.(*os.File); ok {
		if width, _, err := term.GetSize(f.Fd()); err == nil && width > 0 {
			if width < 56 {
				return 56
			}
			if width > 100 {
				return 100
			}
			return width - 2
		}
	}
	return 78
}

func isTerminalFile(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}

// RenderReport formats and prints the structured WTF-CLI analysis report.
func (r *Renderer) RenderReport(rep Report, lang string) {
	b := i18n.Get(lang)

	if !r.Color || r.Accessible {
		r.renderPlain(rep, b)
		return
	}

	lr := lipgloss.NewRenderer(r.Out)
	lr.SetColorProfile(termenv.ANSI256)

	titleStyle := lr.NewStyle().Bold(true).Foreground(lipgloss.Color("86"))
	labelStyle := lr.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	cmdStyle := lr.NewStyle().Bold(true).Foreground(lipgloss.Color("229"))
	mutedStyle := lr.NewStyle().Foreground(lipgloss.Color("243"))
	simStyle := lr.NewStyle().Bold(true).Foreground(lipgloss.Color("213"))
	verifyStyle := lr.NewStyle().Foreground(lipgloss.Color("42"))

	riskColor := "42" // green
	switch rep.Risk {
	case security.RiskMedium:
		riskColor = "214" // yellow/orange
	case security.RiskHigh:
		riskColor = "196" // red
	}
	riskStyle := lr.NewStyle().Bold(true).Foreground(lipgloss.Color(riskColor))

	var sb strings.Builder
	sb.WriteString(titleStyle.Render(b.BannerTitle))
	if rep.ProviderInfo != "" {
		sb.WriteString("  " + mutedStyle.Render("("+rep.ProviderInfo+")"))
	}
	sb.WriteString("\n")
	if rep.Simulated {
		sb.WriteString(simStyle.Render("["+b.SimulatedDemo+"]") + "\n")
	}
	sb.WriteString("\n")

	if rep.Classification != "" && !r.Compact {
		sb.WriteString(labelStyle.Render(b.Classification) + ": " + mutedStyle.Render(rep.Classification) + "\n\n")
	}
	if rep.Problem != "" {
		sb.WriteString(labelStyle.Render(b.Problem) + "\n" + rep.Problem + "\n\n")
	}
	if rep.Cause != "" {
		sb.WriteString(labelStyle.Render(b.Cause) + "\n" + rep.Cause + "\n\n")
	}
	if rep.Explanation != "" && !r.Compact {
		sb.WriteString(labelStyle.Render(b.Explanation) + "\n" + rep.Explanation + "\n\n")
	}
	if rep.Solution != "" {
		sb.WriteString(labelStyle.Render(b.Solution) + "\n" + rep.Solution + "\n\n")
	}
	if rep.Command != "" {
		sb.WriteString(labelStyle.Render(b.Command) + "\n" + cmdStyle.Render(rep.Command) + "\n\n")
	}
	if len(rep.Alternatives) > 0 && !r.Compact {
		sb.WriteString(labelStyle.Render(b.Alternatives) + "\n")
		for _, alt := range rep.Alternatives {
			sb.WriteString("  • " + alt + "\n")
		}
		sb.WriteString("\n")
	}
	if len(rep.Warnings) > 0 {
		warnStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("208"))
		for _, w := range rep.Warnings {
			sb.WriteString(warnStyle.Render("⚠ "+w) + "\n")
		}
		sb.WriteString("\n")
	}
	if rep.Assumptions != "" && !r.Compact {
		sb.WriteString(labelStyle.Render(b.Assumptions) + "\n" + mutedStyle.Render(rep.Assumptions) + "\n\n")
	}
	if rep.Verification != "" {
		sb.WriteString(labelStyle.Render(b.Verification) + "\n" + verifyStyle.Render(rep.Verification) + "\n\n")
	}

	riskText := string(rep.Risk)
	if riskText == "" {
		riskText = string(security.RiskLow)
	}
	sb.WriteString(labelStyle.Render(b.Risk+": ") + riskStyle.Render(strings.ToUpper(riskText)))
	if rep.Confidence != "" {
		sb.WriteString("   " + labelStyle.Render(b.Confidence+": ") + rep.Confidence)
	}

	boxWidth := r.Width
	if boxWidth <= 0 {
		boxWidth = 76
	}
	box := lr.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("63")).
		Padding(1, 2).
		Width(boxWidth)

	fmt.Fprintln(r.Out, box.Render(strings.TrimSpace(sb.String())))
}

func (r *Renderer) renderPlain(rep Report, b i18n.Bundle) {
	fmt.Fprintln(r.Out, "[WTF-CLI]")
	if rep.Simulated {
		fmt.Fprintf(r.Out, "NOTICE: %s\n", b.SimulatedDemo)
	}
	if rep.ProviderInfo != "" {
		fmt.Fprintf(r.Out, "PROVIDER: %s\n", rep.ProviderInfo)
	}
	if rep.Classification != "" && !r.Compact {
		fmt.Fprintf(r.Out, "%s: %s\n", b.Classification, rep.Classification)
	}
	fmt.Fprintln(r.Out)
	if rep.Problem != "" {
		fmt.Fprintf(r.Out, "%s:\n%s\n\n", b.Problem, rep.Problem)
	}
	if rep.Cause != "" {
		fmt.Fprintf(r.Out, "%s:\n%s\n\n", b.Cause, rep.Cause)
	}
	if rep.Explanation != "" && !r.Compact {
		fmt.Fprintf(r.Out, "%s:\n%s\n\n", b.Explanation, rep.Explanation)
	}
	if rep.Solution != "" {
		fmt.Fprintf(r.Out, "%s:\n%s\n\n", b.Solution, rep.Solution)
	}
	if rep.Command != "" {
		fmt.Fprintf(r.Out, "%s:\n%s\n\n", b.Command, rep.Command)
	}
	if len(rep.Alternatives) > 0 && !r.Compact {
		fmt.Fprintf(r.Out, "%s:\n", b.Alternatives)
		for _, alt := range rep.Alternatives {
			fmt.Fprintf(r.Out, "- %s\n", alt)
		}
		fmt.Fprintln(r.Out)
	}
	if len(rep.Warnings) > 0 {
		for _, w := range rep.Warnings {
			fmt.Fprintf(r.Out, "WARNING: %s\n", w)
		}
		fmt.Fprintln(r.Out)
	}
	if rep.Assumptions != "" && !r.Compact {
		fmt.Fprintf(r.Out, "%s:\n%s\n\n", b.Assumptions, rep.Assumptions)
	}
	if rep.Verification != "" {
		fmt.Fprintf(r.Out, "%s:\n%s\n\n", b.Verification, rep.Verification)
	}
	riskText := string(rep.Risk)
	if riskText == "" {
		riskText = string(security.RiskLow)
	}
	fmt.Fprintf(r.Out, "%s: %s\n", b.Risk, riskText)
	if rep.Confidence != "" {
		fmt.Fprintf(r.Out, "%s: %s\n", b.Confidence, rep.Confidence)
	}
}

// RenderDoctor prints diagnostic checks grouped by section.
func (r *Renderer) RenderDoctor(rep doctor.Report, lang string) {
	b := i18n.Get(lang)
	if r.Color && !r.Accessible {
		hdr := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86")).Render(b.DoctorTitle)
		fmt.Fprintln(r.Out, hdr)
	} else {
		fmt.Fprintf(r.Out, "[%s]\n", b.DoctorTitle)
	}

	lastSection := ""
	for _, c := range rep.Checks {
		if c.Section != lastSection {
			lastSection = c.Section
			if r.Color && !r.Accessible {
				sec := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39")).Render("\n" + c.Section)
				fmt.Fprintln(r.Out, sec)
			} else {
				fmt.Fprintf(r.Out, "\n== %s ==\n", c.Section)
			}
		}

		badge := fmt.Sprintf("[%s]", c.Status)
		if r.Color && !r.Accessible {
			color := "243"
			switch c.Status {
			case doctor.StatusOK:
				color = "42"
			case doctor.StatusWarn:
				color = "214"
			case doctor.StatusFail:
				color = "196"
			}
			badge = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(color)).Render(badge)
		}
		fmt.Fprintf(r.Out, "  %s %-22s %s\n", badge, c.Name, c.Detail)
	}
}

// FormatMarkdownReport converts a Report to clean Markdown for file export.
func FormatMarkdownReport(rep Report) string {
	var sb strings.Builder
	sb.WriteString("# WTF-CLI Diagnostic Report\n\n")
	if rep.ProviderInfo != "" {
		fmt.Fprintf(&sb, "- **Provider:** %s\n", rep.ProviderInfo)
	}
	if rep.Classification != "" {
		fmt.Fprintf(&sb, "- **Classification:** %s\n", rep.Classification)
	}
	fmt.Fprintf(&sb, "- **Risk Level:** %s\n", rep.Risk)
	if rep.Confidence != "" {
		fmt.Fprintf(&sb, "- **Confidence:** %s\n", rep.Confidence)
	}
	sb.WriteString("\n")
	if rep.Problem != "" {
		sb.WriteString("## Problem\n\n" + rep.Problem + "\n\n")
	}
	if rep.Cause != "" {
		sb.WriteString("## Root Cause\n\n" + rep.Cause + "\n\n")
	}
	if rep.Explanation != "" {
		sb.WriteString("## Explanation\n\n" + rep.Explanation + "\n\n")
	}
	if rep.Solution != "" {
		sb.WriteString("## Suggested Solution\n\n" + rep.Solution + "\n\n")
	}
	if rep.Command != "" {
		sb.WriteString("```sh\n" + rep.Command + "\n```\n\n")
	}
	if len(rep.Alternatives) > 0 {
		sb.WriteString("## Alternative Solutions\n\n")
		for _, a := range rep.Alternatives {
			sb.WriteString("- " + a + "\n")
		}
		sb.WriteString("\n")
	}
	if len(rep.Warnings) > 0 {
		sb.WriteString("## Safety Warnings\n\n")
		for _, w := range rep.Warnings {
			sb.WriteString("- " + w + "\n")
		}
		sb.WriteString("\n")
	}
	if rep.Verification != "" {
		sb.WriteString("## Verification\n\n" + rep.Verification + "\n\n")
	}
	return sb.String()
}

// Info prints an informational message to stderr so piped stdout stays clean.
func (r *Renderer) Info(msg string) {
	if r.Color && !r.Accessible {
		style := lipgloss.NewStyle().Foreground(lipgloss.Color("39"))
		fmt.Fprintln(r.Err, style.Render(msg))
		return
	}
	fmt.Fprintln(r.Err, msg)
}

// Warn prints a warning message to stderr.
func (r *Renderer) Warn(msg string) {
	if r.Color && !r.Accessible {
		style := lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
		fmt.Fprintln(r.Err, style.Render("⚠ "+msg))
		return
	}
	fmt.Fprintln(r.Err, "WARNING: "+msg)
}

// Spinner displays a lightweight loading indicator on interactive TTY stderr.
type Spinner struct {
	r    *Renderer
	msg  string
	stop chan struct{}
	once sync.Once
	wg   sync.WaitGroup
}

// StartSpinner starts a non-blocking spinner if stderr is a TTY.
func (r *Renderer) StartSpinner(msg string) *Spinner {
	s := &Spinner{
		r:    r,
		msg:  msg,
		stop: make(chan struct{}),
	}
	if !isTerminalFile(r.Err) || r.Accessible {
		return s
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
		i := 0
		ticker := time.NewTicker(90 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-s.stop:
				fmt.Fprintf(r.Err, "\r%s\r", strings.Repeat(" ", len(msg)+6))
				return
			case <-ticker.C:
				fmt.Fprintf(r.Err, "\r%s %s", frames[i%len(frames)], msg)
				i++
			}
		}
	}()
	return s
}

// Stop halts the spinner and clears its line.
func (s *Spinner) Stop() {
	if s == nil {
		return
	}
	s.once.Do(func() {
		close(s.stop)
		s.wg.Wait()
	})
}
