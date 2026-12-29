# Example Plugin: Terraform Error Analyzer

This reference plugin implements the `wtf-plugin/v1` JSON-over-stdio protocol.

## Validate Before Trusting

```sh
wtf plugin validate examples/plugins/terraform-analyzer/plugin.json
```

## Install & Explicitly Trust

1. Copy `examples/plugins/terraform-analyzer` into your WTF-CLI plugin directory (`$(wtf config path | xargs dirname)/plugins/terraform-analyzer`).
2. Pre-compile for fast execution (recommended over `go run`):
   ```sh
   go build -o terraform-analyzer .
   ```
   and update `"command": "./terraform-analyzer"`, `"args": []` in `plugin.json`.
3. Inspect `plugin.json` permissions, then explicitly trust it:
   ```sh
   wtf plugin trust terraform-analyzer
   ```

WTF-CLI **never** executes untrusted third-party plugins automatically and **always** runs Privacy Shield before sending sanitized text on stdin.
