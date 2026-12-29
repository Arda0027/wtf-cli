# WTF-CLI Architecture

## Pipeline Overview

```
stdin / args ──▶ Bounded Reader ──▶ Privacy Shield ──▶ Error Pattern Engine
                                           │                    │
                                           ▼                    ▼
                                   (Sanitized Context)   (Ecosystem Signatures)
                                           │                    │
                                           └────────┬───────────┘
                                                    ▼
                                            AI Provider Router
                                      ┌─────────────┴─────────────┐
                                      ▼                           ▼
                               Ollama (Local)            Cloud (OpenAI-compat)
                                      │                           │
                                      └─────────────┬─────────────┘
                                                    ▼
                                          Safe Fix Engine (Risk Audit)
                                                    │
                                                    ▼
                                       Terminal UX (Lipgloss / Plain)
```

## Packages

- `cmd/wtf`: Minimal entrypoint delegating to `internal/cli.Execute()`.
- `internal/cli`: Cobra command tree (`explain`, `fix`, `why`, `debug`, `ask`, `doctor`, `history`, `config`, `version`) and interactive REPL.
- `internal/config`: Zero-config defaults, XDG/OS config persistence (`0600`), environment overrides (`AI_API_KEY`, `AI_BASE_URL`, `AI_MODEL`), and secret masking.
- `internal/privacy`: Regex-based Privacy Shield redacting API keys, tokens, passwords, URL credentials, JWTs, and private keys before any AI call or history write.
- `internal/security`: Independent Safe Fix Engine classifying commands as Low/Medium/High risk, flagging destructive/elevated/pipe-to-shell commands, and managing OS clipboard copy.
- `internal/ai`, `internal/ollama`, `internal/cloud`, `internal/provider`: Provider abstraction, Ollama model auto-discovery (`qwen2.5-coder`, `llama3.2`, etc.), and OpenAI-compatible cloud client.
- `internal/analyzer`: Bounded stdin reader (head+tail preservation), multi-ecosystem pattern detector, structured prompt builder, and response parser.
- `internal/context`: Privacy-safe project context inspector (language, package manager, read-only git status, sensitive path guard).
- `internal/doctor`: Read-only system diagnostics.
- `internal/history`: Opt-in local sanitized history.
- `internal/i18n`: Multilingual UI and AI prompt support (`en`, `tr`, `de`, `es`, `fr`).
- `internal/terminal`: Lipgloss box renderer with `NO_COLOR` and non-TTY plain-text fallback.
