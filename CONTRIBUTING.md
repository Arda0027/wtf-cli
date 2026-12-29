# Contributing to WTF-CLI

Thank you for helping make **WTF-CLI** better!

## Principles
- **Privacy & Security First**: Never log secrets, never upload project files automatically, and never execute AI-generated commands without explicit user confirmation.
- **Minimal Dependencies**: Prefer the Go standard library. Keep binary size small and startup fast.
- **Zero Config by Default**: Everything should work out of the box with local Ollama.

## Development Workflow
1. Fork and clone the repository.
2. Run tests locally:
   ```sh
   gofmt -w .
   go vet ./...
   go test ./...
   ```
3. Do not require a live Ollama server in unit tests; use `net/http/httptest` mocks.
4. Submit a pull request using the PR template.
