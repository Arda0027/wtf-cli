# WTF-CLI

> **"Your terminal knows what went wrong. Now it knows how to fix it."**

WTF-CLI is a lightweight, privacy-first, open-source AI terminal copilot written in Go. It reads piped terminal errors, redacts secrets locally, diagnoses root causes using local Ollama (or optional OpenAI-compatible cloud APIs), and suggests safe, independently risk-assessed fixes—without ever executing commands automatically.

---

## Features

- **Pipe Mode First**: `some_command 2>&1 | wtf` with bounded input reading that preserves error tails.
- **Zero Config & Local-First AI**: Automatically connects to local Ollama (`http://localhost:11434`) and discovers installed models (`qwen2.5-coder`, `llama3.2`, etc.) without auto-downloading anything.
- **OpenAI-Compatible Cloud Fallback**: Optional support via `AI_API_KEY`, `AI_BASE_URL`, and `AI_MODEL` with explicit cloud disclosure before sending sanitized data.
- **Privacy Shield**: Automatically redacts API keys (`sk_live_...`, `ghp_...`, `AKIA...`), passwords, JWTs, URL credentials, and private keys (`[REDACTED_SECRET]`) before leaving your machine.
- **Safe Fix Engine**: Independently evaluates every suggested command for destructive actions (`rm -rf`, `git reset --hard`), elevated privileges (`sudo`), and pipe-to-shell patterns. Never auto-executes; supports `[y]es / [c]opy / [N]o`.
- **Intelligent Error Engine**: Built-in pattern detection for Go, Python, Node.js, npm, pnpm, Git, Docker, Bash/Zsh, and PowerShell—including offline heuristic fallback.
- **Git & Docker Assistants**: `wtf debug git` and `wtf debug docker` inspect read-only diagnostics without modifying repositories or containers.
- **System Doctor**: `wtf doctor` checks Go, Ollama, installed models, shell, PATH, Git, Docker, and network connectivity.
- **Opt-In History**: Disabled by default; stores sanitized summaries only when enabled (`wtf history enable`).
- **Multilingual**: Supports English (`en`), Turkish (`tr`), German (`de`), Spanish (`es`), and French (`fr`).
- **Polished Terminal UX**: Lipgloss-styled output that automatically respects `NO_COLOR` and non-interactive pipes.

---

## Installation

### From Source (Go 1.23+)

```sh
git clone https://github.com/wtf-cli/wtf-cli.git
cd wtf-cli
make install
```

Or directly with `go install`:

```sh
go install github.com/wtf-cli/wtf-cli/cmd/wtf@latest
```

### Build Binary Manually

```sh
go build -o wtf ./cmd/wtf
```

---

## Quick Start

```sh
# 1. Check your environment
wtf doctor

# 2. Pipe any failing command into wtf
go build ./... 2>&1 | wtf

# 3. Ask for a safe fix with interactive confirmation/copy
npm run build 2>&1 | wtf fix

# 4. Debug Git or Docker safely
wtf debug git
wtf debug docker my-container

# 5. Start interactive assistant
wtf
```

---

## Commands

| Command | Description |
| :--- | :--- |
| `wtf` | Analyze piped stdin, answer a direct question, or launch interactive mode |
| `wtf explain` | Explain a terminal error or command |
| `wtf fix` | Suggest safe fixes and alternatives with confirmation/copy prompt |
| `wtf why` | Focus on root cause analysis |
| `wtf debug [git\|docker]` | Debug general errors, Git state, or Docker containers (read-only) |
| `wtf ask <question>` | Ask a technical terminal question |
| `wtf doctor` | Run read-only system & AI diagnostics |
| `wtf history [enable\|disable\|clear]` | Manage optional local sanitized history |
| `wtf config [list\|get\|set\|path]` | View or update configuration |
| `wtf version` | Print version and build target |

---

## Environment Variables

| Variable | Purpose |
| :--- | :--- |
| `AI_API_KEY` | API key for OpenAI-compatible cloud fallback |
| `AI_BASE_URL` | Base URL for OpenAI-compatible API (default: `https://api.openai.com/v1`) |
| `AI_MODEL` | Override model name |
| `WTF_OLLAMA_URL` / `OLLAMA_HOST` | Override local Ollama endpoint (default: `http://localhost:11434`) |
| `NO_COLOR` | Disable ANSI colors in terminal output |

---

## Architecture & Docs

- [Architecture Overview](docs/architecture.md)
- [Usage Examples](examples/usage.md)
- [Contributing Guide](CONTRIBUTING.md)
- [Security Policy](SECURITY.md)

---

## Roadmap

- **v0.1**: Pipe mode, Ollama auto-discovery, cloud fallback, error explanation, Privacy Shield
- **v0.2**: Safe Fix Engine, interactive mode, `wtf doctor`, opt-in `wtf history`
- **v0.3**: Git assistant (`wtf debug git`), Docker assistant (`wtf debug docker`), stack trace analysis
- **v0.4**: Project context engine, multilingual support (`en`, `tr`, `de`, `es`, `fr`), cross-platform release CI
- **v1.0**: Stable release, plugin architecture, shell completion & extended benchmarks

---

## License

MIT License — see [LICENSE](LICENSE).
