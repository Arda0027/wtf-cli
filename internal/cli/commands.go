package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
	"github.com/wtf-cli/wtf-cli/internal/analyzer"
	"github.com/wtf-cli/wtf-cli/internal/config"
	"github.com/wtf-cli/wtf-cli/internal/doctor"
	"github.com/wtf-cli/wtf-cli/internal/history"
	"github.com/wtf-cli/wtf-cli/internal/i18n"
	"github.com/wtf-cli/wtf-cli/internal/playground"
	"github.com/wtf-cli/wtf-cli/internal/plugin"
	"github.com/wtf-cli/wtf-cli/internal/privacy"
	"github.com/wtf-cli/wtf-cli/internal/project"
	"github.com/wtf-cli/wtf-cli/internal/provider"
	"github.com/wtf-cli/wtf-cli/internal/terminal"
)

// BuildInfo holds version metadata injected at build time via -ldflags.
type BuildInfo struct {
	Version string
	Commit  string
	Date    string
}

// Package-level ldflags defaults so Makefile/scripts injecting cli.Version work cleanly.
var (
	Version = "1.0.0"
	Commit  = "dev"
	Date    = "unknown"
)

// NewRootCmd constructs the complete Cobra command tree for WTF-CLI.
func NewRootCmd(build BuildInfo) *cobra.Command {
	if build.Version == "" {
		build.Version = Version
	}
	if build.Commit == "" {
		build.Commit = Commit
	}
	if build.Date == "" {
		build.Date = Date
	}

	var opts runtimeOptions

	rootCmd := &cobra.Command{
		Use:   "wtf [error or question]",
		Short: "Your terminal broke. WTF knows why.",
		Long:  "WTF-CLI — Local-first, privacy-shielded AI terminal copilot that turns cryptic errors into safe, verifiable fixes.",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Mode = "explain"
			return handleAnalyzeCommand(cmd.Context(), args, opts)
		},
	}

	pf := rootCmd.PersistentFlags()
	pf.BoolVar(&opts.IncludeCtx, "context", false, "Inspect bounded non-sensitive project context")
	pf.BoolVar(&opts.Compact, "compact", false, "Compact terminal output")
	pf.BoolVar(&opts.Detailed, "detailed", false, "Detailed terminal output")
	pf.BoolVar(&opts.Accessible, "accessible", false, "Screen-reader-friendly plain output")
	pf.BoolVar(&opts.NoColor, "no-color", false, "Disable ANSI colors")
	pf.BoolVar(&opts.LocalOnly, "local", false, "Enforce local-only mode (block all cloud requests)")
	pf.StringVar(&opts.ModelOverride, "model", "", "Override AI model for this command")
	pf.StringVar(&opts.ProviderOver, "provider", "", "Override AI provider (auto|ollama|cloud)")
	pf.StringVar(&opts.LangOverride, "lang", "", "Output language (en|tr|de|es|fr)")
	pf.StringVar(&opts.ExportMD, "export", "", "Export diagnostic report to a Markdown file")
	pf.BoolVar(&opts.OfflineOnly, "offline", false, "Use deterministic analyzers only (skip AI calls)")
	pf.BoolVar(&opts.NonInteract, "non-interactive", false, "Disable interactive prompts")
	pf.StringVar(&opts.FilePath, "file", "", "Read terminal log from file instead of stdin")

	rootCmd.AddCommand(
		newExplainCmd(&opts),
		newFixCmd(&opts),
		newWhyCmd(&opts),
		newDebugCmd(&opts),
		newAskCmd(&opts),
		newReviewCmd(&opts),
		newDoctorCmd(&opts),
		newHistoryCmd(&opts),
		newDemoCmd(&opts),
		newConfigCmd(&opts),
		newPluginCmd(),
		newVersionCmd(build),
	)

	return rootCmd
}

func handleAnalyzeCommand(ctx context.Context, args []string, opts runtimeOptions) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	r := terminal.NewRenderer(os.Stdout, os.Stderr)

	input, hasInput, err := collectInput(ctx, cfg, r, args, opts)
	if err != nil {
		return err
	}

	if !hasInput {
		if opts.NonInteract || !r.IsTTY {
			return errors.New("no error input provided; pipe output (`cmd 2>&1 | wtf`) or pass text as an argument, or try `wtf demo`")
		}
		return runInteractiveCopilot(ctx, cfg, r, opts)
	}

	out, err := runDiagnosis(ctx, cfg, r, input, opts)
	if err != nil {
		return err
	}

	if opts.Mode == "fix" || opts.Mode == "debug" {
		if err := runFixOrAutopilot(ctx, cfg, r, out, opts); err != nil {
			return err
		}
	} else {
		r.RenderReport(out.Report, cfg.Language)
	}

	if opts.ExportMD != "" {
		if err := exportMarkdownFile(opts.ExportMD, terminal.FormatMarkdownReport(out.Report)); err != nil {
			return err
		}
		r.Info("Exported Markdown report to " + opts.ExportMD)
	}
	return nil
}

func collectInput(ctx context.Context, cfg *config.Config, r *terminal.Renderer, args []string, opts runtimeOptions) (string, bool, error) {
	if opts.UseDiff {
		diff, err := project.ReadGitDiff(ctx, "", opts.StagedDiff)
		if err != nil {
			return "", false, err
		}
		if strings.TrimSpace(diff) == "" {
			return "", false, errors.New("git diff is empty (stage or modify files first)")
		}
		question := strings.Join(args, " ")
		if question != "" {
			return "QUESTION: " + question + "\n\nGIT DIFF:\n" + diff, true, nil
		}
		return "Review the following git diff for bugs, security risks, and test gaps:\n\n" + diff, true, nil
	}

	if opts.FilePath != "" {
		if privacy.IsSensitiveFile(opts.FilePath) {
			if opts.NonInteract {
				return "", false, fmt.Errorf("refusing to read sensitive file %q in non-interactive mode", opts.FilePath)
			}
			fmt.Fprintf(r.Err, "Warning: %q matches a sensitive file pattern. Inspect sanitized content? [y/N]: ", opts.FilePath)
			line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
			ans := strings.ToLower(strings.TrimSpace(line))
			if ans != "y" && ans != "yes" {
				return "", false, errors.New("cancelled reading sensitive file")
			}
		}
		f, err := os.Open(opts.FilePath)
		if err != nil {
			return "", false, err
		}
		defer f.Close()
		txt, trunc, err := analyzer.ReadBounded(f, cfg.MaxInputBytes)
		if err != nil {
			return "", false, err
		}
		if trunc {
			r.Warn(fmt.Sprintf("Input truncated to %d bytes (max_input_bytes).", cfg.MaxInputBytes))
		}
		if len(args) > 0 {
			txt = strings.Join(args, " ") + "\n\n" + txt
		}
		return txt, strings.TrimSpace(txt) != "", nil
	}

	var parts []string
	if analyzer.IsPiped(os.Stdin) {
		piped, trunc, err := analyzer.ReadBounded(os.Stdin, cfg.MaxInputBytes)
		if err != nil {
			return "", false, err
		}
		if trunc {
			r.Warn(fmt.Sprintf("Piped stdin truncated to %d bytes (max_input_bytes).", cfg.MaxInputBytes))
		}
		if strings.TrimSpace(piped) != "" {
			parts = append(parts, piped)
		}
	}
	if len(args) > 0 {
		parts = append(parts, strings.Join(args, " "))
	}
	joined := strings.TrimSpace(strings.Join(parts, "\n\n"))
	return joined, joined != "", nil
}

func runInteractiveCopilot(ctx context.Context, cfg *config.Config, r *terminal.Renderer, opts runtimeOptions) error {
	b := i18n.Get(cfg.Language)
	r.Info(b.InteractiveHdr)
	r.Info(b.InteractiveTip)

	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 4096), 64*1024)

	for {
		fmt.Fprint(r.Err, "\nwtf> ")
		if !scanner.Scan() {
			break
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		switch strings.ToLower(line) {
		case "exit", "quit", ":q":
			r.Info(b.Goodbye)
			return nil
		case "/compact":
			opts.Compact = !opts.Compact
			r.Info(fmt.Sprintf("Compact mode: %t", opts.Compact))
			continue
		case "/doctor":
			rep := doctor.Run(ctx, cfg, doctor.Options{})
			r.RenderDoctor(rep, cfg.Language)
			continue
		case "/demo":
			sc, derr := playground.Get("npm")
			if derr == nil {
				r.RenderReport(terminal.Report{
					Problem:        sc.Diagnosis.Problem,
					Cause:          sc.Diagnosis.RootCause,
					Explanation:    sc.Diagnosis.Explanation,
					Solution:       sc.Diagnosis.Solution,
					Command:        sc.Diagnosis.Command,
					Alternatives:   sc.Diagnosis.Alternatives,
					Risk:           sc.Risk.Risk,
					Confidence:     sc.Diagnosis.Confidence,
					Classification: fmt.Sprintf("%s / %s", sc.Diagnosis.Ecosystem, sc.Diagnosis.Category),
					ProviderInfo:   "WTF Playground (offline deterministic demo)",
					Simulated:      true,
				}, cfg.Language)
			}
			continue
		case "/model":
			models, provName, derr := provider.DiscoverModels(ctx, cfg)
			if derr != nil || len(models) == 0 {
				r.Warn(fmt.Sprintf("Cannot switch models (%s): %v", provName, derr))
				continue
			}
			chosen, serr := terminal.RunModelSelector(models, cfg.Model, r.Err)
			if serr != nil {
				r.Warn(serr.Error())
				continue
			}
			if chosen != "" {
				cfg.Model = chosen
				_ = config.Save(cfg)
				r.Info("Active model switched to: " + chosen)
			}
			continue
		}

		out, err := runDiagnosis(ctx, cfg, r, line, opts)
		if err != nil {
			r.Warn(err.Error())
			continue
		}
		r.RenderReport(out.Report, cfg.Language)
	}
	return scanner.Err()
}

func newExplainCmd(base *runtimeOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "explain [error or command]",
		Short: "Explain a terminal error, stack trace, or command",
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := *base
			opts.Mode = "explain"
			return handleAnalyzeCommand(cmd.Context(), args, opts)
		},
	}
}

func newFixCmd(base *runtimeOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "fix [error or command]",
		Short: "Propose, confirm, execute, and verify safe repair commands",
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := *base
			opts.Mode = "fix"
			return handleAnalyzeCommand(cmd.Context(), args, opts)
		},
	}
}

func newWhyCmd(base *runtimeOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "why [error or exit code]",
		Short: "Investigate the deep root cause of a failure",
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := *base
			opts.Mode = "why"
			return handleAnalyzeCommand(cmd.Context(), args, opts)
		},
	}
}

func newDebugCmd(base *runtimeOptions) *cobra.Command {
	var useDiff, staged bool
	cmd := &cobra.Command{
		Use:   "debug [error or context]",
		Short: "Launch WTF Autopilot guided troubleshooting workflow",
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := *base
			opts.Mode = "debug"
			opts.UseDiff = useDiff
			opts.StagedDiff = staged
			return handleAnalyzeCommand(cmd.Context(), args, opts)
		},
	}
	cmd.Flags().BoolVar(&useDiff, "diff", false, "Analyze local git diff")
	cmd.Flags().BoolVar(&staged, "staged", false, "Analyze staged git diff")
	return cmd
}

func newAskCmd(base *runtimeOptions) *cobra.Command {
	var useDiff, staged bool
	cmd := &cobra.Command{
		Use:   "ask [question]",
		Short: "Ask the AI terminal copilot a question (optionally with piped logs)",
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := *base
			opts.Mode = "ask"
			opts.UseDiff = useDiff
			opts.StagedDiff = staged
			return handleAnalyzeCommand(cmd.Context(), args, opts)
		},
	}
	cmd.Flags().BoolVar(&useDiff, "diff", false, "Include local git diff in context")
	cmd.Flags().BoolVar(&staged, "staged", false, "Include staged git diff")
	return cmd
}

func newReviewCmd(base *runtimeOptions) *cobra.Command {
	var staged bool
	cmd := &cobra.Command{
		Use:   "review",
		Short: "Review local git diff for bugs, security risks, and test gaps",
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := *base
			opts.Mode = "review"
			opts.UseDiff = true
			opts.StagedDiff = staged
			return handleAnalyzeCommand(cmd.Context(), args, opts)
		},
	}
	cmd.Flags().BoolVar(&staged, "staged", false, "Review staged changes only")
	return cmd
}

func newDoctorCmd(base *runtimeOptions) *cobra.Command {
	var runAI, runEnv, runDeps, runNet, asJSON bool
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Run AI, Environment, Dependency, and Network diagnostics",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			r := terminal.NewRenderer(os.Stdout, os.Stderr)
			if base.NoColor {
				r.Color = false
			}
			if base.Accessible || cfg.AccessibleMode {
				r.Accessible = true
				r.Color = false
			}
			rep := doctor.Run(cmd.Context(), cfg, doctor.Options{
				RunAI:      runAI,
				RunEnv:     runEnv,
				RunDeps:    runDeps,
				RunNetwork: runNet,
			})
			if asJSON {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(rep)
			}
			r.RenderDoctor(rep, cfg.Language)
			return nil
		},
	}
	cmd.Flags().BoolVar(&runAI, "ai", false, "Check AI provider & Ollama status")
	cmd.Flags().BoolVar(&runEnv, "env", false, "Check shell, OS, and developer tools")
	cmd.Flags().BoolVar(&runDeps, "deps", false, "Check local project dependency manifests")
	cmd.Flags().BoolVar(&runNet, "network", false, "Check DNS resolution and proxy configuration")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output diagnostics as JSON")
	return cmd
}

func newHistoryCmd(base *runtimeOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "history",
		Short: "Inspect opt-in sanitized diagnostic history, stats, or export Markdown",
		RunE: func(cmd *cobra.Command, args []string) error {
			return listHistory(base.ExportMD)
		},
	}

	cmd.AddCommand(
		&cobra.Command{
			Use:   "list",
			Short: "List recorded sanitized diagnostic entries",
			RunE: func(cmd *cobra.Command, args []string) error {
				return listHistory(base.ExportMD)
			},
		},
		&cobra.Command{
			Use:   "search <query>",
			Short: "Search recorded sanitized history",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				entries, err := history.LoadAll()
				if err != nil {
					return err
				}
				matches := history.Search(entries, args[0])
				fmt.Printf("Matched %d history entries:\n", len(matches))
				for _, e := range matches {
					fmt.Printf("- [%s] (%s/%s) %s\n", e.Timestamp.Format("2006-01-02 15:04"), e.Ecosystem, e.Category, e.Problem)
				}
				return nil
			},
		},
		&cobra.Command{
			Use:   "stats",
			Short: "Display local developer diagnostic statistics",
			RunE: func(cmd *cobra.Command, args []string) error {
				entries, err := history.LoadAll()
				if err != nil {
					return err
				}
				st := history.ComputeStats(entries)
				fmt.Printf("Total diagnoses: %d\nVerified fixes:  %d\nSecrets redacted:%d\n",
					st.TotalDiagnoses, st.VerifiedFixes, st.SecretsRedacted)
				return nil
			},
		},
		&cobra.Command{
			Use:   "export <file.md>",
			Short: "Export sanitized history and stats to a Markdown report",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				entries, err := history.LoadAll()
				if err != nil {
					return err
				}
				md := history.ExportMarkdown(entries)
				if err := exportMarkdownFile(args[0], md); err != nil {
					return err
				}
				fmt.Printf("Exported %d history entries to %s\n", len(entries), args[0])
				return nil
			},
		},
		&cobra.Command{
			Use:   "enable",
			Short: "Enable opt-in sanitized diagnostic history storage",
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg, err := config.Load()
				if err != nil {
					return err
				}
				_ = cfg.Set("history_enabled", "true")
				if err := config.Save(cfg); err != nil {
					return err
				}
				fmt.Println("Opt-in sanitized diagnostic history enabled.")
				return nil
			},
		},
		&cobra.Command{
			Use:   "disable",
			Short: "Disable local diagnostic history storage",
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg, err := config.Load()
				if err != nil {
					return err
				}
				_ = cfg.Set("history_enabled", "false")
				if err := config.Save(cfg); err != nil {
					return err
				}
				fmt.Println("Local diagnostic history disabled.")
				return nil
			},
		},
		&cobra.Command{
			Use:   "clear",
			Short: "Delete all local diagnostic history",
			RunE: func(cmd *cobra.Command, args []string) error {
				if err := history.Clear(); err != nil {
					return err
				}
				fmt.Println("Local diagnostic history cleared.")
				return nil
			},
		},
	)
	return cmd
}

func listHistory(exportPath string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	entries, err := history.LoadAll()
	if err != nil {
		return err
	}
	if !cfg.HistoryEnabled {
		fmt.Println("History storage is disabled by default for privacy.")
		fmt.Println("Enable opt-in sanitized history with: wtf config set history_enabled true")
	}
	if exportPath != "" {
		if err := exportMarkdownFile(exportPath, history.ExportMarkdown(entries)); err != nil {
			return err
		}
		fmt.Printf("Exported %d history entries to %s\n", len(entries), exportPath)
		return nil
	}
	if len(entries) == 0 {
		fmt.Println("No sanitized history entries recorded.")
		return nil
	}
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		fmt.Printf("[%s] (%s/%s) %s\n", e.Timestamp.Format("2006-01-02 15:04"), e.Ecosystem, e.Category, e.Problem)
	}
	return nil
}

func newDemoCmd(base *runtimeOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "demo [git|docker|python|npm|go|k8s]",
		Short: "Run a simulated offline playground demonstration (no Ollama required)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			r := terminal.NewRenderer(os.Stdout, os.Stderr)
			if base.Compact {
				r.Compact = true
			}
			if base.NoColor {
				r.Color = false
			}
			if base.Accessible || cfg.AccessibleMode {
				r.Accessible = true
				r.Color = false
			}

			topic := ""
			if len(args) == 1 {
				topic = args[0]
			} else if r.IsTTY && !base.NonInteract && !r.Accessible {
				chosen, serr := terminal.RunDemoSelector(playground.Topics(), r.Err)
				if serr == nil && chosen != "" {
					topic = chosen
				}
			}
			if topic == "" {
				topic = "npm"
			}
			sc, err := playground.Get(topic)
			if err != nil {
				return err
			}

			fmt.Fprintf(r.Out, "\nDemo Scenario: %s\nCommand: %s\n\nSimulated Terminal Output:\n%s\n\n", sc.Title, sc.CommandRun, sc.SampleError)

			rep := terminal.Report{
				Problem:        sc.Diagnosis.Problem,
				Cause:          sc.Diagnosis.RootCause,
				Explanation:    sc.Diagnosis.Explanation,
				Solution:       sc.Diagnosis.Solution,
				Command:        sc.Diagnosis.Command,
				Alternatives:   sc.Diagnosis.Alternatives,
				Risk:           sc.Risk.Risk,
				Warnings:       sc.Risk.Warnings,
				Confidence:     sc.Diagnosis.Confidence,
				Classification: fmt.Sprintf("%s / %s", sc.Diagnosis.Ecosystem, sc.Diagnosis.Category),
				ProviderInfo:   "WTF Playground (offline deterministic demo)",
				Simulated:      true,
			}
			r.RenderReport(rep, cfg.Language)
			fmt.Fprintf(r.Out, "Available demos: %s\n", strings.Join(playground.Topics(), ", "))
			return nil
		},
	}
}

func newConfigCmd(base *runtimeOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Inspect and update WTF-CLI configuration and active AI model",
		RunE: func(cmd *cobra.Command, args []string) error {
			return showConfig()
		},
	}

	cmd.AddCommand(
		&cobra.Command{
			Use:   "show",
			Short: "Show current configuration (secrets masked)",
			RunE: func(cmd *cobra.Command, args []string) error {
				return showConfig()
			},
		},
		&cobra.Command{
			Use:   "path",
			Short: "Print configuration file path",
			RunE: func(cmd *cobra.Command, args []string) error {
				p, err := config.FilePath()
				if err != nil {
					return err
				}
				fmt.Println(p)
				return nil
			},
		},
		&cobra.Command{
			Use:   "get <key>",
			Short: "Get a configuration value (secrets masked)",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg, err := config.Load()
				if err != nil {
					return err
				}
				val, err := cfg.Get(args[0])
				if err != nil {
					return err
				}
				fmt.Println(val)
				return nil
			},
		},
		&cobra.Command{
			Use:   "set <key> <value>",
			Short: "Set and persist a configuration key",
			Args:  cobra.ExactArgs(2),
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg, err := config.Load()
				if err != nil {
					return err
				}
				if err := cfg.Set(args[0], args[1]); err != nil {
					return err
				}
				if err := config.Save(cfg); err != nil {
					return err
				}
				val, _ := cfg.Get(args[0])
				fmt.Printf("Updated %s = %s\n", args[0], val)
				return nil
			},
		},
		&cobra.Command{
			Use:   "models [model-name]",
			Short: "List discovered AI models or switch the active model",
			Args:  cobra.MaximumNArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg, err := config.Load()
				if err != nil {
					return err
				}
				if len(args) == 1 {
					if err := cfg.Set("model", args[0]); err != nil {
						return err
					}
					if err := config.Save(cfg); err != nil {
						return err
					}
					fmt.Printf("Switched active model to %s\n", cfg.Model)
					return nil
				}
				models, provName, err := provider.DiscoverModels(cmd.Context(), cfg)
				if err != nil {
					return fmt.Errorf("failed discovering models (%s): %w", provName, err)
				}
				fmt.Printf("Discovered %d model(s) via %s:\n", len(models), provName)
				for _, m := range models {
					marker := " "
					if m == cfg.Model {
						marker = "*"
					}
					fmt.Printf(" %s %s\n", marker, m)
				}
				r := terminal.NewRenderer(os.Stdout, os.Stderr)
				if r.IsTTY && !base.NonInteract && len(models) > 0 {
					chosen, serr := terminal.RunModelSelector(models, cfg.Model, r.Err)
					if serr == nil && chosen != "" {
						cfg.Model = chosen
						if err := config.Save(cfg); err != nil {
							return err
						}
						fmt.Printf("Switched active model to %s\n", chosen)
					}
				}
				return nil
			},
		},
		&cobra.Command{
			Use:   "reset",
			Short: "Reset configuration to defaults",
			RunE: func(cmd *cobra.Command, args []string) error {
				def := config.Default()
				if err := config.Save(def); err != nil {
					return err
				}
				fmt.Println("Configuration reset to defaults.")
				return nil
			},
		},
	)

	return cmd
}

func showConfig() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg.RedactedCopy(), "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

func newPluginCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "plugin",
		Short: "Inspect, validate, and explicitly trust community analyzer plugins",
	}

	cmd.AddCommand(
		&cobra.Command{
			Use:   "list",
			Short: "List discovered plugins and trust status (never executes plugins)",
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg, err := config.Load()
				if err != nil {
					return err
				}
				manifests, err := plugin.Discover()
				if err != nil {
					return err
				}
				if len(manifests) == 0 {
					dir, _ := plugin.Dir()
					fmt.Printf("No plugins installed in %s\n", dir)
					return nil
				}
				for _, m := range manifests {
					status := "untrusted"
					if cfg.IsPluginTrusted(m.ID) {
						status = "trusted"
					}
					fmt.Printf("- %s (%s) [%s] — %s\n", m.ID, m.Version, status, m.Description)
				}
				return nil
			},
		},
		&cobra.Command{
			Use:   "validate <plugin.json>",
			Short: "Validate a plugin manifest schema, permissions, and compatibility",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				m, err := plugin.LoadManifest(args[0])
				if err != nil {
					return err
				}
				fmt.Printf("Valid plugin manifest: %s v%s (protocol=%s, permissions=%v)\n",
					m.ID, m.Version, m.ProtocolVersion, m.Permissions)
				return nil
			},
		},
		&cobra.Command{
			Use:   "trust <plugin-id>",
			Short: "Explicitly trust a validated plugin to run on sanitized input",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg, err := config.Load()
				if err != nil {
					return err
				}
				cfg.TrustPlugin(args[0])
				if err := config.Save(cfg); err != nil {
					return err
				}
				fmt.Printf("Trusted plugin %q.\n", args[0])
				return nil
			},
		},
		&cobra.Command{
			Use:   "untrust <plugin-id>",
			Short: "Revoke trust for a plugin",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg, err := config.Load()
				if err != nil {
					return err
				}
				cfg.UntrustPlugin(args[0])
				if err := config.Save(cfg); err != nil {
					return err
				}
				fmt.Printf("Removed trust for plugin %q.\n", args[0])
				return nil
			},
		},
	)
	return cmd
}

func newVersionCmd(build BuildInfo) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print WTF-CLI version and build information",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("wtf version %s (commit=%s, built=%s, %s/%s, %s)\n",
				build.Version, build.Commit, build.Date, runtime.GOOS, runtime.GOARCH, runtime.Version())
		},
	}
}
