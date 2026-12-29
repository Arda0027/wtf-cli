package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wtf-cli/wtf-cli/internal/ai"
	"github.com/wtf-cli/wtf-cli/internal/analyzer"
	"github.com/wtf-cli/wtf-cli/internal/autopilot"
	"github.com/wtf-cli/wtf-cli/internal/config"
	"github.com/wtf-cli/wtf-cli/internal/history"
	"github.com/wtf-cli/wtf-cli/internal/i18n"
	"github.com/wtf-cli/wtf-cli/internal/plugin"
	"github.com/wtf-cli/wtf-cli/internal/privacy"
	"github.com/wtf-cli/wtf-cli/internal/project"
	"github.com/wtf-cli/wtf-cli/internal/provider"
	"github.com/wtf-cli/wtf-cli/internal/security"
	"github.com/wtf-cli/wtf-cli/internal/terminal"
)

type runtimeOptions struct {
	Mode          string
	IncludeCtx    bool
	Compact       bool
	Detailed      bool
	Accessible    bool
	NoColor       bool
	LocalOnly     bool
	ModelOverride string
	ProviderOver  string
	LangOverride  string
	ExportMD      string
	OfflineOnly   bool
	NonInteract   bool
	StagedDiff    bool
	UseDiff       bool
	FilePath      string
}

type diagnosticOutcome struct {
	Report       terminal.Report
	Diagnosis    analyzer.Diagnosis
	Sanitized    privacy.Result
	ProviderUsed string
}

func runDiagnosis(ctx context.Context, cfg *config.Config, r *terminal.Renderer, rawInput string, opts runtimeOptions) (diagnosticOutcome, error) {
	if opts.LangOverride != "" {
		_ = cfg.Set("language", opts.LangOverride)
	}
	if opts.ModelOverride != "" {
		cfg.Model = opts.ModelOverride
	}
	if opts.ProviderOver != "" {
		_ = cfg.Set("provider", opts.ProviderOver)
	}
	if opts.LocalOnly {
		cfg.LocalOnly = true
	}
	if opts.Compact {
		r.Compact = true
	} else if opts.Detailed {
		r.Compact = false
	} else {
		r.Compact = cfg.CompactMode
	}
	if opts.Accessible || cfg.AccessibleMode {
		r.Accessible = true
		r.Color = false
	}
	if opts.NoColor {
		r.Color = false
	}

	b := i18n.Get(cfg.Language)

	// 1. Privacy Shield sanitization BEFORE deterministic/plugin/AI analysis.
	san := privacy.Sanitize(rawInput)
	if san.RedactedCount > 0 {
		r.Info(fmt.Sprintf(b.PrivacyNotice, san.RedactedCount))
	}

	// 2. Deterministic error classification BEFORE invoking AI.
	diag := analyzer.Analyze(san.Sanitized)

	// 3. Trusted community plugins (only explicitly trusted plugins!).
	pluginSummary := runTrustedPlugins(ctx, cfg, san.Sanitized)

	// 4. Optional opt-in project context inspection.
	projSummary := ""
	if opts.IncludeCtx || cfg.IncludeProjectContext {
		pctx := project.Inspect(ctx, "")
		if len(pctx.SensitiveFiles) > 0 {
			r.Info(fmt.Sprintf("Privacy Shield excluded %d sensitive project file(s) (%s).",
				len(pctx.SensitiveFiles), strings.Join(pctx.SensitiveFiles, ", ")))
		}
		projSummary = pctx.Summary()
	}

	rep := terminal.Report{
		Problem:        diag.Problem,
		Cause:          diag.RootCause,
		Explanation:    diag.Explanation,
		Solution:       diag.Solution,
		Command:        diag.Command,
		Alternatives:   diag.Alternatives,
		Confidence:     diag.Confidence,
		Assumptions:    diag.Assumptions,
		Classification: fmt.Sprintf("%s / %s", diag.Ecosystem, diag.Category),
		ProviderInfo:   "deterministic analyzer",
	}

	if pluginSummary != nil && pluginSummary.Matched {
		if rep.Problem == "" {
			rep.Problem = pluginSummary.Problem
		}
		if rep.Cause == "" {
			rep.Cause = pluginSummary.Cause
		}
		if rep.Explanation == "" {
			rep.Explanation = pluginSummary.Explanation
		}
		if rep.Solution == "" {
			rep.Solution = pluginSummary.Solution
		}
		if rep.Command == "" {
			rep.Command = pluginSummary.Command
		}
		if len(rep.Alternatives) == 0 {
			rep.Alternatives = pluginSummary.Alternatives
		}
		rep.ProviderInfo = "deterministic + trusted plugin"
	}

	// 5. Try AI provider unless offline-only requested.
	var aiErr error
	if !opts.OfflineOnly {
		prov, perr := provider.Resolve(ctx, cfg)
		if perr != nil {
			aiErr = perr
		} else {
			if prov.IsCloud() && !cfg.CloudConsent {
				if opts.NonInteract {
					aiErr = errors.New("cloud AI requires explicit interactive consent (run interactively or set cloud_consent=true)")
				} else {
					disc := privacy.BuildCloudDisclosure(cfg.CloudBaseURL, cfg.Model, san, 400)
					if !terminal.ConfirmCloud(nil, r.Err, disc.Endpoint, disc.Model, disc.RedactedCount, disc.PayloadPreview, cfg.Language) {
						aiErr = errors.New("cloud request declined by user")
					}
				}
			}
			if aiErr == nil {
				pre := analyzer.FormatPreAnalysis(diag)
				langName := i18n.LanguageName(cfg.EffectiveAILanguage())
				sysPrompt, userPrompt := ai.BuildDiagnosticPrompts(opts.Mode, langName, pre, san.Sanitized, projSummary)

				sp := r.StartSpinner(b.Analyzing)
				resp, gerr := prov.Generate(ctx, ai.Request{
					SystemPrompt: sysPrompt,
					UserPrompt:   userPrompt,
					Model:        cfg.Model,
					Temperature:  0.1,
				})
				sp.Stop()

				if gerr != nil {
					aiErr = gerr
				} else {
					parsed := ai.ParseStructuredReport(resp.Content)
					mergeStructuredAI(&rep, parsed)
					rep.ProviderInfo = fmt.Sprintf("%s: %s", resp.Provider, resp.Model)
				}
			}
		}
	}

	// If AI was unavailable, provide honest fallback using deterministic findings.
	if aiErr != nil {
		if !diag.Matched && (pluginSummary == nil || !pluginSummary.Matched) {
			return diagnosticOutcome{}, fmt.Errorf("%w\nTip: Run `wtf demo` for an offline showcase, `wtf doctor` to inspect Ollama, or set AI_API_KEY", aiErr)
		}
		rep.ProviderInfo = "deterministic offline (AI unavailable)"
		if rep.Assumptions == "" {
			rep.Assumptions = fmt.Sprintf("AI provider unavailable (%v); showing deterministic diagnosis.", aiErr)
		}
	}

	// 6. Independent security evaluation of any proposed command.
	if rep.Command != "" {
		assess := security.EvaluateCommand(rep.Command)
		rep.Risk = assess.Risk
		rep.Warnings = assess.Warnings
		if opts.Mode == "fix" || opts.Mode == "debug" {
			rep.Verification = b.UnverifiedNote
		}
	} else {
		rep.Risk = security.RiskLow
	}

	// 7. Record opt-in sanitized history (never stores raw input!).
	_ = history.Record(cfg, history.Entry{
		Command:         opts.Mode,
		Category:        string(diag.Category),
		Ecosystem:       diag.Ecosystem,
		Problem:         rep.Problem,
		Cause:           rep.Cause,
		Solution:        rep.Solution,
		SuggestedCmd:    rep.Command,
		Risk:            string(rep.Risk),
		Confidence:      rep.Confidence,
		Provider:        rep.ProviderInfo,
		SecretsRedacted: san.RedactedCount,
	})

	return diagnosticOutcome{
		Report:       rep,
		Diagnosis:    diag,
		Sanitized:    san,
		ProviderUsed: rep.ProviderInfo,
	}, nil
}

func mergeStructuredAI(rep *terminal.Report, aiRep ai.StructuredReport) {
	if aiRep.Problem != "" {
		rep.Problem = aiRep.Problem
	}
	if aiRep.Cause != "" {
		rep.Cause = aiRep.Cause
	}
	if aiRep.Explanation != "" {
		rep.Explanation = aiRep.Explanation
	}
	if aiRep.Solution != "" {
		rep.Solution = aiRep.Solution
	}
	if aiRep.Command != "" {
		rep.Command = aiRep.Command
	}
	if len(aiRep.Alternatives) > 0 {
		rep.Alternatives = aiRep.Alternatives
	}
	if aiRep.Confidence != "" {
		rep.Confidence = aiRep.Confidence
	}
	if aiRep.Assumptions != "" {
		rep.Assumptions = aiRep.Assumptions
	}
	if aiRep.Risk != "" {
		rep.Risk = security.RiskLevel(aiRep.Risk)
	}
}

func runTrustedPlugins(ctx context.Context, cfg *config.Config, sanitized string) *plugin.Output {
	if cfg == nil || len(cfg.TrustedPlugins) == 0 {
		return nil
	}
	dir, err := plugin.Dir()
	if err != nil {
		return nil
	}
	manifests, err := plugin.Discover()
	if err != nil {
		return nil
	}
	for _, m := range manifests {
		if !cfg.IsPluginTrusted(m.ID) {
			continue
		}
		pDir := filepath.Join(dir, m.ID)
		out, err := plugin.Execute(ctx, cfg, m, pDir, sanitized)
		if err == nil && out != nil && out.Matched {
			return out
		}
	}
	return nil
}

func runFixOrAutopilot(ctx context.Context, cfg *config.Config, r *terminal.Renderer, out diagnosticOutcome, opts runtimeOptions) error {
	b := i18n.Get(cfg.Language)

	sess := autopilot.BuildSession(
		out.Sanitized.Sanitized,
		out.Diagnosis,
		out.Report.Cause,
		out.Report.Solution,
		out.Report.Command,
		out.Report.Alternatives,
	)

	if len(sess.Plan) == 0 {
		r.RenderReport(out.Report, cfg.Language)
		r.Info("No executable repair commands were suggested for this issue.")
		return nil
	}

	if opts.Mode == "debug" {
		r.Info(fmt.Sprintf("%s — %d likely cause(s), %d step(s) planned", b.AutopilotTitle, len(sess.LikelyCauses), len(sess.Plan)))
	}

	r.RenderReport(out.Report, cfg.Language)

	if opts.NonInteract {
		r.Info("Non-interactive mode: command execution skipped. Run interactively to confirm and verify fixes.")
		return nil
	}

	wd, _ := os.Getwd()
	err := sess.Run(ctx, wd, func(cctx context.Context, step autopilot.PlanStep) (autopilot.Action, error) {
		return terminal.PromptStepConfirmation(cctx, r, step, cfg.Language)
	})
	if err != nil {
		return err
	}

	fmt.Fprintln(r.Out)
	if sess.VerifiedSteps > 0 {
		r.Info(fmt.Sprintf("Verified %d repair step(s) via bounded diagnostic checks.", sess.VerifiedSteps))
	}
	for _, st := range sess.Plan {
		fmt.Fprintf(r.Out, "  Step %d [%s]: %s\n", st.Index, st.Status, st.Title)
		if st.ErrorMsg != "" {
			fmt.Fprintf(r.Out, "    Detail: %s\n", st.ErrorMsg)
		}
	}
	if len(sess.RemainingProblems) > 0 {
		r.Warn("Remaining items / unverified steps:")
		for _, rem := range sess.RemainingProblems {
			fmt.Fprintf(r.Err, "  - %s\n", rem)
		}
	}
	return nil
}

func exportMarkdownFile(path string, content string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return fmt.Errorf("failed writing markdown export %s: %w", path, err)
	}
	return nil
}
