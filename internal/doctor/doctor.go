package doctor

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/wtf-cli/wtf-cli/internal/config"
	"github.com/wtf-cli/wtf-cli/internal/ollama"
	"github.com/wtf-cli/wtf-cli/internal/privacy"
)

// Status indicates the health of an individual check.
type Status string

const (
	StatusOK   Status = "OK"
	StatusWarn Status = "WARN"
	StatusFail Status = "FAIL"
	StatusInfo Status = "INFO"
)

// Check represents a single doctor diagnostic check.
type Check struct {
	Section string `json:"section"`
	Name    string `json:"name"`
	Status  Status `json:"status"`
	Detail  string `json:"detail"`
}

// Report aggregates all diagnostic checks run by `wtf doctor`.
type Report struct {
	Checks []Check `json:"checks"`
}

// Options selects which doctor diagnostics to execute.
type Options struct {
	WorkDir    string
	RunAI      bool
	RunEnv     bool
	RunDeps    bool
	RunNetwork bool
	DNSHost    string // Defaults to "github.com" when RunNetwork is true
}

// Run executes the requested diagnostic suites without uploading project data or leaking secrets.
func Run(ctx context.Context, cfg *config.Config, opts Options) Report {
	if !opts.RunAI && !opts.RunEnv && !opts.RunDeps && !opts.RunNetwork {
		opts.RunAI = true
		opts.RunEnv = true
		opts.RunDeps = true
		opts.RunNetwork = true
	}
	if opts.WorkDir == "" {
		if wd, err := os.Getwd(); err == nil {
			opts.WorkDir = wd
		}
	}

	var rep Report
	if opts.RunAI {
		rep.Checks = append(rep.Checks, checkAI(ctx, cfg)...)
	}
	if opts.RunEnv {
		rep.Checks = append(rep.Checks, checkEnv()...)
	}
	if opts.RunDeps {
		rep.Checks = append(rep.Checks, checkDeps(opts.WorkDir)...)
	}
	if opts.RunNetwork {
		host := opts.DNSHost
		if host == "" {
			host = "github.com"
		}
		rep.Checks = append(rep.Checks, checkNetwork(ctx, cfg, host)...)
	}
	return rep
}

func checkAI(ctx context.Context, cfg *config.Config) []Check {
	var checks []Check

	ol := ollama.NewClient(cfg.OllamaURL, 3*time.Second)
	start := time.Now()
	if err := ol.Ping(ctx); err != nil {
		checks = append(checks, Check{
			Section: "AI Engine",
			Name:    "Local Ollama",
			Status:  StatusWarn,
			Detail:  fmt.Sprintf("Not reachable at %s (%v). Deterministic analyzers & `wtf demo` remain available.", cfg.OllamaURL, err),
		})
	} else {
		lat := time.Since(start).Round(time.Millisecond)
		models, merr := ol.ListModels(ctx)
		if merr != nil {
			checks = append(checks, Check{
				Section: "AI Engine",
				Name:    "Local Ollama",
				Status:  StatusWarn,
				Detail:  fmt.Sprintf("Reachable (%s), failed listing models: %v", lat, merr),
			})
		} else if len(models) == 0 {
			checks = append(checks, Check{
				Section: "AI Engine",
				Name:    "Local Ollama",
				Status:  StatusWarn,
				Detail:  fmt.Sprintf("Reachable at %s (%s), 0 models installed. Run `ollama pull qwen2.5-coder` or `ollama pull llama3.2`.", cfg.OllamaURL, lat),
			})
		} else {
			selected, _ := ollama.SelectModel(models, cfg.Model)
			checks = append(checks, Check{
				Section: "AI Engine",
				Name:    "Local Ollama",
				Status:  StatusOK,
				Detail:  fmt.Sprintf("Reachable at %s (%s), %d model(s) installed, active=%q", cfg.OllamaURL, lat, len(models), selected),
			})
		}
	}

	if cfg.LocalOnly {
		checks = append(checks, Check{
			Section: "AI Engine",
			Name:    "Privacy Mode",
			Status:  StatusOK,
			Detail:  "local_only=true (cloud API calls strictly blocked)",
		})
	} else if cfg.CloudAPIKey != "" {
		checks = append(checks, Check{
			Section: "AI Engine",
			Name:    "Cloud Fallback",
			Status:  StatusInfo,
			Detail:  fmt.Sprintf("Configured endpoint %s (key masked, consent=%t)", cfg.CloudBaseURL, cfg.CloudConsent),
		})
	} else {
		checks = append(checks, Check{
			Section: "AI Engine",
			Name:    "Cloud Fallback",
			Status:  StatusInfo,
			Detail:  "Not configured (zero cloud credentials required)",
		})
	}

	return checks
}

func checkEnv() []Check {
	checks := []Check{
		{
			Section: "Environment",
			Name:    "Platform",
			Status:  StatusInfo,
			Detail:  fmt.Sprintf("%s/%s, Go runtime %s", runtime.GOOS, runtime.GOARCH, runtime.Version()),
		},
		{
			Section: "Environment",
			Name:    "Shell",
			Status:  StatusInfo,
			Detail:  detectShell(),
		},
		{
			Section: "Environment",
			Name:    "Terminal Color",
			Status:  StatusInfo,
			Detail:  colorStatus(),
		},
	}

	tools := []string{"git", "go", "node", "npm", "pnpm", "python", "docker", "kubectl"}
	for _, t := range tools {
		path, err := exec.LookPath(t)
		if err != nil {
			checks = append(checks, Check{
				Section: "Environment",
				Name:    "Tool: " + t,
				Status:  StatusInfo,
				Detail:  "not installed in PATH",
			})
			continue
		}
		checks = append(checks, Check{
			Section: "Environment",
			Name:    "Tool: " + t,
			Status:  StatusOK,
			Detail:  path,
		})
	}
	return checks
}

func checkDeps(workDir string) []Check {
	var checks []Check
	exists := func(rel string) bool {
		_, err := os.Stat(filepath.Join(workDir, rel))
		return err == nil
	}

	foundAny := false
	if exists("go.mod") {
		foundAny = true
		if exists("go.sum") {
			checks = append(checks, Check{Section: "Dependencies", Name: "Go Modules", Status: StatusOK, Detail: "go.mod and go.sum present"})
		} else {
			checks = append(checks, Check{Section: "Dependencies", Name: "Go Modules", Status: StatusWarn, Detail: "go.mod present without go.sum (may need `go mod tidy`)"})
		}
	}
	if exists("package.json") {
		foundAny = true
		switch {
		case !exists("node_modules"):
			checks = append(checks, Check{Section: "Dependencies", Name: "Node Packages", Status: StatusWarn, Detail: "package.json found but node_modules is missing (run `npm install` or `pnpm install`)"})
		case exists("package-lock.json") && exists("pnpm-lock.yaml"):
			checks = append(checks, Check{Section: "Dependencies", Name: "Node Packages", Status: StatusWarn, Detail: "Both package-lock.json and pnpm-lock.yaml exist; remove the unused lockfile to avoid drift"})
		default:
			checks = append(checks, Check{Section: "Dependencies", Name: "Node Packages", Status: StatusOK, Detail: "package.json and node_modules present"})
		}
	}
	if exists("requirements.txt") || exists("pyproject.toml") {
		foundAny = true
		venv := os.Getenv("VIRTUAL_ENV")
		if venv == "" && !exists(".venv") && !exists("venv") {
			checks = append(checks, Check{Section: "Dependencies", Name: "Python Env", Status: StatusWarn, Detail: "Python manifest detected without an active VIRTUAL_ENV or .venv directory"})
		} else {
			checks = append(checks, Check{Section: "Dependencies", Name: "Python Env", Status: StatusOK, Detail: "Python project manifest and virtual environment detected"})
		}
	}
	if !foundAny {
		checks = append(checks, Check{Section: "Dependencies", Name: "Project Manifests", Status: StatusInfo, Detail: "No Go, Node, or Python manifests found in current directory"})
	}
	return checks
}

func checkNetwork(ctx context.Context, cfg *config.Config, dnsHost string) []Check {
	var checks []Check

	for _, envName := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY"} {
		if val := strings.TrimSpace(os.Getenv(envName)); val != "" {
			checks = append(checks, Check{
				Section: "Network",
				Name:    envName,
				Status:  StatusInfo,
				Detail:  privacy.Sanitize(val).Sanitized,
			})
		}
	}

	dCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	start := time.Now()
	addrs, err := net.DefaultResolver.LookupHost(dCtx, dnsHost)
	if err != nil {
		checks = append(checks, Check{
			Section: "Network",
			Name:    "DNS Lookup (" + dnsHost + ")",
			Status:  StatusWarn,
			Detail:  fmt.Sprintf("DNS resolution failed or offline: %v", err),
		})
	} else {
		checks = append(checks, Check{
			Section: "Network",
			Name:    "DNS Lookup (" + dnsHost + ")",
			Status:  StatusOK,
			Detail:  fmt.Sprintf("Resolved %d address(es) in %s", len(addrs), time.Since(start).Round(time.Millisecond)),
		})
	}

	// Verify local loopback resolution for Ollama host
	localCtx, localCancel := context.WithTimeout(ctx, 2*time.Second)
	defer localCancel()
	if _, lerr := net.DefaultResolver.LookupHost(localCtx, "localhost"); lerr != nil {
		checks = append(checks, Check{
			Section: "Network",
			Name:    "Localhost Loopback",
			Status:  StatusWarn,
			Detail:  fmt.Sprintf("localhost resolution issue: %v", lerr),
		})
	} else {
		checks = append(checks, Check{
			Section: "Network",
			Name:    "Localhost Loopback",
			Status:  StatusOK,
			Detail:  fmt.Sprintf("localhost resolves cleanly (Ollama target %s)", cfg.OllamaURL),
		})
	}

	return checks
}

func detectShell() string {
	if s := os.Getenv("SHELL"); s != "" {
		return s
	}
	if os.Getenv("PSModulePath") != "" {
		return "PowerShell"
	}
	if c := os.Getenv("ComSpec"); c != "" {
		return c
	}
	return "unknown"
}

func colorStatus() string {
	if os.Getenv("NO_COLOR") != "" {
		return "disabled (NO_COLOR is set)"
	}
	if os.Getenv("TERM") == "dumb" {
		return "disabled (TERM=dumb)"
	}
	return "enabled on interactive TTY"
}
