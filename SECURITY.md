# Security Policy

## Reporting a Vulnerability
If you discover a security vulnerability in WTF-CLI (such as secret leakage, unsafe command execution, or privilege escalation), please report it privately via GitHub Security Advisories or email the maintainers directly rather than opening a public issue.

## Security Guarantees
- **Privacy Shield**: API keys, tokens, passwords, URL credentials, and private key blocks are redacted locally before any data is sent to an AI provider or written to optional history.
- **Safe Fix Engine**: AI-suggested commands are independently evaluated for destructive patterns, elevated privileges, and pipe-to-shell constructs. Commands are **never** executed automatically.
- **Cloud Disclosure**: When using a cloud OpenAI-compatible API, WTF-CLI displays a disclosure and requires explicit user consent before sending sanitized context.
- **Local-Only Mode**: Setting `local_only` to `true` (or passing `--local`) strictly blocks all outbound cloud AI requests.
