package security

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// RiskLevel represents the independent risk assessment of a suggested command.
type RiskLevel string

const (
	RiskLow    RiskLevel = "Low"
	RiskMedium RiskLevel = "Medium"
	RiskHigh   RiskLevel = "High"
)

const (
	defaultExecTimeout = 45 * time.Second
	maxOutputBytes     = 64 * 1024
)

// Assessment describes the safety evaluation of a command.
type Assessment struct {
	Command     string
	Risk        RiskLevel
	Warnings    []string
	IsElevated  bool
	Destructive bool
	PipeToShell bool
	DataLoss    bool
	SafeToOffer bool
}

// ExecutionResult captures the outcome of an explicitly confirmed, bounded execution.
type ExecutionResult struct {
	Command   string
	Output    string
	Truncated bool
	Duration  time.Duration
	ExitCode  int
}

type patternRule struct {
	re          *regexp.Regexp
	risk        RiskLevel
	warning     string
	destructive bool
	elevated    bool
	pipeToShell bool
	dataLoss    bool
}

var riskRules = []patternRule{
	{
		re:          regexp.MustCompile(`(?i)\b(curl|wget|iwr|invoke-webrequest)\b.*\|\s*(sh|bash|zsh|pwsh|powershell|cmd|iex)\b`),
		risk:        RiskHigh,
		warning:     "Pipes remote content directly into a shell interpreter",
		destructive: true,
		pipeToShell: true,
	},
	{
		re:          regexp.MustCompile(`(?i)\brm\s+(-[a-zA-Z]*r[a-zA-Z]*f|-[a-zA-Z]*f[a-zA-Z]*r|--recursive\s+--force|--force\s+--recursive)\b`),
		risk:        RiskHigh,
		warning:     "Recursive forced file deletion (permanent data loss)",
		destructive: true,
		dataLoss:    true,
	},
	{
		re:          regexp.MustCompile(`(?i)\b(del|erase)\s+.*(/s|/q)|Remove-Item\s+.*-Recurse`),
		risk:        RiskHigh,
		warning:     "Recursive Windows/PowerShell file deletion (permanent data loss)",
		destructive: true,
		dataLoss:    true,
	},
	{
		re:          regexp.MustCompile(`(?i)\b(mkfs|fdisk|parted|format\s+[a-z]:|diskpart|dd\s+if=.*of=/dev/)\b`),
		risk:        RiskHigh,
		warning:     "Low-level disk/partition operation (high risk of data loss)",
		destructive: true,
		dataLoss:    true,
	},
	{
		re:          regexp.MustCompile(`(?i)\bgit\s+(reset\s+--hard|clean\s+-[a-zA-Z]*f|push\s+.*(--force|-f\b)|branch\s+-D)\b`),
		risk:        RiskHigh,
		warning:     "Destructive Git operation that can discard local or remote history",
		destructive: true,
		dataLoss:    true,
	},
	{
		re:          regexp.MustCompile(`(?i)\bdocker\s+(system\s+prune|volume\s+prune|rm\s+-f|rmi\s+-f)\b`),
		risk:        RiskHigh,
		warning:     "Destructive Docker cleanup or forced container/image removal",
		destructive: true,
		dataLoss:    true,
	},
	{
		re:          regexp.MustCompile(`(?i)\bkubectl\s+(delete|drain|cordon)\b`),
		risk:        RiskHigh,
		warning:     "Modifies or deletes live Kubernetes resources",
		destructive: true,
		dataLoss:    true,
	},
	{
		re:          regexp.MustCompile(`(?i)\b(drop\s+table|drop\s+database|truncate\s+table|delete\s+from\s+\w+\s*;)`),
		risk:        RiskHigh,
		warning:     "Destructive SQL statement (permanent data loss)",
		destructive: true,
		dataLoss:    true,
	},
	{
		re:      regexp.MustCompile(`(?i)\bchmod\s+(-R\s+)?777\b`),
		risk:    RiskHigh,
		warning: "Grants world-writable permissions (security risk)",
	},
	{
		re:       regexp.MustCompile(`(?i)(^|\s|;|&|\|)(sudo|su|doas|runas|gsudo|pkexec)\b`),
		risk:     RiskMedium,
		warning:  "Requires elevated/administrator privileges",
		elevated: true,
	},
	{
		re:          regexp.MustCompile(`(?i)\b(rm|rmdir|unlink|mv|chmod|chown|kill|killall|pkill|taskkill|stop-process)\b`),
		risk:        RiskMedium,
		warning:     "Modifies or deletes files or terminates processes",
		destructive: true,
	},
	{
		re:      regexp.MustCompile(`(?i)\b(npm\s+install\s+-g|pip\s+install|brew\s+install|apt(-get)?\s+(install|remove|purge)|choco\s+install|winget\s+install|systemctl\s+(restart|stop|disable))\b`),
		risk:    RiskMedium,
		warning: "Modifies system packages or services",
	},
}

// EvaluateCommand independently inspects a suggested shell command for risk,
// destructive operations, elevated privileges, data loss, and remote-code-execution patterns.
func EvaluateCommand(cmd string) Assessment {
	trimmed := strings.TrimSpace(cmd)
	a := Assessment{
		Command:     trimmed,
		Risk:        RiskLow,
		SafeToOffer: trimmed != "",
	}
	if trimmed == "" {
		return a
	}

	seenWarn := make(map[string]bool)
	for _, r := range riskRules {
		if r.re.MatchString(trimmed) {
			if r.risk == RiskHigh || (r.risk == RiskMedium && a.Risk == RiskLow) {
				a.Risk = r.risk
			}
			if r.destructive {
				a.Destructive = true
			}
			if r.elevated {
				a.IsElevated = true
			}
			if r.pipeToShell {
				a.PipeToShell = true
			}
			if r.dataLoss {
				a.DataLoss = true
			}
			if !seenWarn[r.warning] {
				seenWarn[r.warning] = true
				a.Warnings = append(a.Warnings, r.warning)
			}
		}
	}

	// Detect shell redirection overwrites to system/config paths
	if strings.Contains(trimmed, "> /etc/") || strings.Contains(trimmed, "> /dev/") {
		a.Risk = RiskHigh
		a.Destructive = true
		a.DataLoss = true
		msg := "Redirects output into system device or /etc configuration path"
		if !seenWarn[msg] {
			seenWarn[msg] = true
			a.Warnings = append(a.Warnings, msg)
		}
	}

	// Multi-line or chained shell commands deserve extra review
	if strings.ContainsAny(trimmed, "\n") && a.Risk == RiskLow {
		a.Risk = RiskMedium
		a.Warnings = append(a.Warnings, "Multi-line command sequence; review each line carefully")
	}

	return a
}

// ExecuteCommand runs a user-confirmed command in the current OS shell.
// It must NEVER be called without explicit interactive user confirmation.
func ExecuteCommand(cmd string, confirmed bool) error {
	_, err := ExecuteBounded(context.Background(), cmd, "", defaultExecTimeout, confirmed)
	return err
}

// ExecuteBounded runs a user-confirmed command with bounded timeout, working directory,
// and output capture limits. It strictly enforces confirmed == true.
func ExecuteBounded(ctx context.Context, cmd, workDir string, timeout time.Duration, confirmed bool) (ExecutionResult, error) {
	if !confirmed {
		return ExecutionResult{}, errors.New("refusing to execute command without explicit user confirmation")
	}
	trimmed := strings.TrimSpace(cmd)
	if trimmed == "" {
		return ExecutionResult{}, errors.New("empty command")
	}
	if timeout <= 0 || timeout > 5*time.Minute {
		timeout = defaultExecTimeout
	}

	execCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var c *exec.Cmd
	if runtime.GOOS == "windows" {
		c = exec.CommandContext(execCtx, "cmd", "/C", trimmed)
	} else {
		c = exec.CommandContext(execCtx, "sh", "-c", trimmed)
	}
	if workDir != "" {
		c.Dir = workDir
	}

	var buf limitedBuffer
	buf.limit = maxOutputBytes
	c.Stdout = &buf
	c.Stderr = &buf

	start := time.Now()
	err := c.Run()
	dur := time.Since(start)

	res := ExecutionResult{
		Command:   trimmed,
		Output:    buf.String(),
		Truncated: buf.truncated,
		Duration:  dur,
	}

	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
		} else {
			res.ExitCode = 1
		}
		if errors.Is(execCtx.Err(), context.DeadlineExceeded) {
			return res, fmt.Errorf("command timed out after %s", timeout)
		}
		return res, fmt.Errorf("command failed (%w): %s", err, strings.TrimSpace(res.Output))
	}
	return res, nil
}

type limitedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if l.limit <= 0 {
		return l.buf.Write(p)
	}
	rem := l.limit - l.buf.Len()
	if rem <= 0 {
		l.truncated = true
		return len(p), nil
	}
	if len(p) > rem {
		l.truncated = true
		_, err := l.buf.Write(p[:rem])
		if err != nil {
			return 0, err
		}
		return len(p), nil
	}
	return l.buf.Write(p)
}

func (l *limitedBuffer) String() string {
	return l.buf.String()
}

// CopyToClipboard copies text to the system clipboard using native OS utilities.
func CopyToClipboard(text string) error {
	if text == "" {
		return errors.New("nothing to copy")
	}

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("clip")
	case "darwin":
		cmd = exec.Command("pbcopy")
	default:
		if _, err := exec.LookPath("wl-copy"); err == nil {
			cmd = exec.Command("wl-copy")
		} else if _, err := exec.LookPath("xclip"); err == nil {
			cmd = exec.Command("xclip", "-selection", "clipboard")
		} else if _, err := exec.LookPath("xsel"); err == nil {
			cmd = exec.Command("xsel", "--clipboard", "--input")
		} else {
			return errors.New("no clipboard utility found (install wl-copy, xclip, or xsel)")
		}
	}

	cmd.Stdin = bytes.NewBufferString(text)
	return cmd.Run()
}
