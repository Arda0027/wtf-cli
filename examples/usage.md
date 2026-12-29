# WTF-CLI Usage Examples

## 1. Pipe Mode (Primary Workflow)

```sh
go build ./... 2>&1 | wtf
npm install 2>&1 | wtf fix
pytest 2>&1 | wtf why
docker compose up 2>&1 | wtf debug docker
```

## 2. Git & Docker Assistants

```sh
wtf debug git
git push 2>&1 | wtf debug git
wtf debug docker my-failing-container
```

## 3. Interactive Mode

```sh
wtf
```

## 4. Multilingual Output

```sh
wtf config set language tr
wtf ask "What does exit code 137 mean in Docker?"
```

## 5. Cloud Fallback (Opt-in)

```sh
export AI_API_KEY="your-key"
export AI_BASE_URL="https://api.openai.com/v1"
export AI_MODEL="gpt-4o-mini"
go test ./... 2>&1 | wtf --yes
```

## 6. Local-Only Enforcement

```sh
wtf config set local_only true
```
