package analyzer

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/wtf-cli/wtf-cli/internal/security"
)

type ruleDef struct {
	id    string
	match func(s string) bool
	build func(s string, entities map[string]string, failedTests []string) Diagnosis
}

var (
	reMissingModulePy = regexp.MustCompile(`No module named ['"]([^'"]+)['"]`)
	reMissingModuleJS = regexp.MustCompile(`Cannot find (?:module|package) ['"]([^'"]+)['"]`)
	reConflictFile    = regexp.MustCompile(`CONFLICT \([^)]+\): Merge conflict in ([^\r\n]+)`)
	reCmdNotFound     = regexp.MustCompile(`(?i)(?:command not found[:\s]*([^\r\n]*)|'([^']+)' is not recognized as|The term '([^']+)' is not recognized|([a-zA-Z0-9_.-]+): command not found)`)
	reGoUndefined     = regexp.MustCompile(`undefined:\s+([A-Za-z0-9_.]+)`)
	reAddrInUsePort   = regexp.MustCompile(`(?i)(?:port\s+is\s+already\s+allocated|EADDRINUSE[^0-9]*(\d+)|:(\d{2,5})\s*(?:\)|:)\s*bind|address already in use)`)
	reHTTPStatus      = regexp.MustCompile(`(?i)\b(?:HTTP(?:/\d(?:\.\d)?)?\s+|status(?:\s+code)?[:=\s]+)(401|403|404|429|500|502|503|504)\b`)
)

func containsAny(s string, needles ...string) bool {
	lower := strings.ToLower(s)
	for _, n := range needles {
		if strings.Contains(lower, strings.ToLower(n)) {
			return true
		}
	}
	return false
}

var deterministicRules = []ruleDef{
	// 1. Git Conflicts & Errors
	{
		id: "git-merge-conflict",
		match: func(s string) bool {
			return containsAny(s, "merge conflict", "fix conflicts and then commit", "<<<<<<< head")
		},
		build: func(s string, entities map[string]string, _ []string) Diagnosis {
			fileHint := "the conflicted file(s)"
			if m := reConflictFile.FindStringSubmatch(s); len(m) == 2 {
				fileHint = strings.TrimSpace(m[1])
				entities["file"] = fileHint
			}
			return Diagnosis{
				Category:    CategoryGitConflict,
				Ecosystem:   "git",
				Problem:     fmt.Sprintf("Git merge conflict detected in %s.", fileHint),
				RootCause:   "Two branches modified overlapping lines in the same file, so Git paused the merge/rebase for manual resolution.",
				Explanation: "Git marked the competing sections with <<<<<<<, =======, and >>>>>>> markers. Choose or combine the changes, remove markers, stage the file, and commit.",
				Solution:    "Inspect conflicted files, resolve conflict markers in your editor, stage the resolved files, and commit or continue.",
				Command:     "git diff --name-only --diff-filter=U",
				VerifyCmd:   "git diff --check",
				Alternatives: []string{
					"Abort the in-progress merge safely with `git merge --abort` (or `git rebase --abort`).",
					"Open a 3-way merge tool with `git mergetool`.",
				},
				Steps: []Step{
					{
						Title:       "List unmerged conflicted files",
						Command:     "git diff --name-only --diff-filter=U",
						Explanation: "Shows every file with unresolved merge conflicts without modifying anything.",
						VerifyCmd:   "git status --short",
						Risk:        security.RiskLow,
					},
					{
						Title:       "Verify no conflict markers remain",
						Command:     "git diff --check",
						Explanation: "Checks working tree files for leftover Git conflict markers or whitespace issues.",
						RollbackCmd: "git merge --abort",
						Risk:        security.RiskLow,
					},
				},
				Confidence: "High (95%)",
			}
		},
	},
	{
		id: "git-index-lock",
		match: func(s string) bool {
			return containsAny(s, ".git/index.lock", "unable to create '.git/index.lock'")
		},
		build: func(s string, _ map[string]string, _ []string) Diagnosis {
			return Diagnosis{
				Category:    CategoryGitConflict,
				Ecosystem:   "git",
				Problem:     "Git repository index is locked by `.git/index.lock`.",
				RootCause:   "Another Git process is currently running or a previous Git command crashed before releasing the lock file.",
				Explanation: "Git uses `.git/index.lock` to prevent concurrent index corruption. Never delete it while an active Git/IDE process is still writing.",
				Solution:    "Verify no Git process is running, then remove the stale lock file and check `git status`.",
				Command:     "git status",
				VerifyCmd:   "git status --short",
				Alternatives: []string{
					"On Unix/macOS: `ps aux | grep git` then remove `.git/index.lock` only if no Git process is active.",
					"On Windows PowerShell: `Get-Process git -ErrorAction SilentlyContinue` before removing `.git\\index.lock`.",
				},
				Confidence: "High (92%)",
			}
		},
	},
	{
		id: "git-non-fast-forward",
		match: func(s string) bool {
			return containsAny(s, "non-fast-forward", "failed to push some refs", "updates were rejected because the remote contains work")
		},
		build: func(s string, _ map[string]string, _ []string) Diagnosis {
			return Diagnosis{
				Category:    CategoryGitConflict,
				Ecosystem:   "git",
				Problem:     "Git push rejected because the remote branch has commits you do not have locally.",
				RootCause:   "Local branch history diverged from upstream.",
				Explanation: "Git blocks non-fast-forward pushes by default to protect remote commits from being overwritten.",
				Solution:    "Fetch and rebase (or merge) remote changes onto your branch before pushing.",
				Command:     "git pull --rebase",
				VerifyCmd:   "git status -sb",
				Alternatives: []string{
					"Merge remote changes instead of rebasing: `git pull --no-rebase`.",
					"Only if intentionally rewriting a personal feature branch: `git push --force-with-lease`.",
				},
				Confidence: "High (93%)",
			}
		},
	},
	{
		id: "git-detached-head",
		match: func(s string) bool {
			return containsAny(s, "head detached at", "you are in 'detached head' state")
		},
		build: func(s string, _ map[string]string, _ []string) Diagnosis {
			return Diagnosis{
				Category:    CategoryGitConflict,
				Ecosystem:   "git",
				Problem:     "Git repository is in detached HEAD state.",
				RootCause:   "HEAD points directly to a commit hash or tag rather than a named branch.",
				Explanation: "New commits made in detached HEAD state are not attached to any branch and can be garbage-collected unless you create a branch.",
				Solution:    "Create a new branch at the current commit or switch back to an existing branch.",
				Command:     "git switch -c recovery-branch",
				VerifyCmd:   "git branch --show-current",
				Alternatives: []string{
					"Return to your main branch: `git switch main`.",
				},
				Confidence: "High (94%)",
			}
		},
	},

	// 2. npm, pnpm, & JavaScript/Node.js Errors
	{
		id: "npm-eresolve",
		match: func(s string) bool {
			return containsAny(s, "npm err! code eresolve", "eresolve unable to resolve dependency tree", "npm error eresolve")
		},
		build: func(s string, _ map[string]string, _ []string) Diagnosis {
			return Diagnosis{
				Category:    CategoryDependency,
				Ecosystem:   "npm",
				Problem:     "npm dependency tree resolution failed due to conflicting peer dependency versions (ERESOLVE).",
				RootCause:   "Two packages require incompatible semver ranges of a shared peer dependency.",
				Explanation: "npm v7+ strictly enforces peer dependencies. Upgrade or align the conflicting packages in `package.json` or inspect the dependency graph.",
				Solution:    "Inspect the conflicting dependency tree with `npm ls` or align package versions in `package.json`.",
				Command:     "npm ls --depth=0",
				VerifyCmd:   "npm install --dry-run",
				Alternatives: []string{
					"Temporary workaround when upstream hasn't bumped peer ranges: `npm install --legacy-peer-deps`.",
					"Force compatible version via `overrides` in `package.json`.",
				},
				Confidence: "High (94%)",
			}
		},
	},
	{
		id: "pnpm-lockfile-mismatch",
		match: func(s string) bool {
			return containsAny(s, "err_pnpm_outdated_lockfile", "err_pnpm_no_matching_version", "err_pnpm_")
		},
		build: func(s string, _ map[string]string, _ []string) Diagnosis {
			return Diagnosis{
				Category:    CategoryDependency,
				Ecosystem:   "pnpm",
				Problem:     "pnpm lockfile or workspace dependency resolution failed.",
				RootCause:   "`package.json` dependencies changed without updating `pnpm-lock.yaml`, or `--frozen-lockfile` blocked a lockfile update.",
				Explanation: "pnpm blocks implicit lockfile updates in CI (`--frozen-lockfile`) to keep builds deterministic.",
				Solution:    "Update `pnpm-lock.yaml` locally and verify frozen-lockfile installation.",
				Command:     "pnpm install",
				VerifyCmd:   "pnpm install --frozen-lockfile",
				Alternatives: []string{
					"Verify registry version availability with `pnpm view <pkg> versions`.",
				},
				Confidence: "High (92%)",
			}
		},
	},
	{
		id: "node-missing-module",
		match: func(s string) bool {
			return containsAny(s, "cannot find module", "err_module_not_found", "cannot find package")
		},
		build: func(s string, entities map[string]string, _ []string) Diagnosis {
			mod := "the required package"
			if m := reMissingModuleJS.FindStringSubmatch(s); len(m) == 2 {
				mod = m[1]
				entities["package"] = mod
			}
			cmd := "npm install"
			if mod != "the required package" && !strings.HasPrefix(mod, ".") && !strings.HasPrefix(mod, "/") {
				cmd = "npm install " + mod
			}
			return Diagnosis{
				Category:    CategoryDependency,
				Ecosystem:   "node",
				Problem:     fmt.Sprintf("Node.js could not resolve module %q.", mod),
				RootCause:   "Dependencies are missing from `node_modules`, omitted in `package.json`, or an ESM relative import path/extension is incorrect.",
				Explanation: "Node checks `node_modules` (or explicit ESM file paths) and fails with MODULE_NOT_FOUND when resolution fails.",
				Solution:    "Install missing dependencies or verify the import path and file extension.",
				Command:     cmd,
				VerifyCmd:   "npm ls --depth=0",
				Alternatives: []string{
					"If using pnpm/yarn, run `pnpm install` or `yarn install`.",
					"If it's a local relative import, verify case sensitivity and `.js` extension.",
				},
				Confidence: "High (90%)",
			}
		},
	},
	{
		id: "js-runtime-error",
		match: func(s string) bool {
			return containsAny(s, "javascript heap out of memory", "typeerror:", "referenceerror:", "syntaxerror: unexpected token")
		},
		build: func(s string, _ map[string]string, _ []string) Diagnosis {
			if containsAny(s, "javascript heap out of memory") {
				return Diagnosis{
					Category:    CategoryStackTrace,
					Ecosystem:   "node",
					Problem:     "Node.js process ran out of V8 heap memory.",
					RootCause:   "A bundler, test runner, or script exceeded the default V8 memory limit.",
					Explanation: "Increase `--max-old-space-size` temporarily or inspect memory leaks / unbounded concurrency.",
					Solution:    "Run Node with an increased heap cap or reduce worker concurrency.",
					Command:     "NODE_OPTIONS=--max-old-space-size=4096 npm run build",
					Alternatives: []string{
						"Capture a heap snapshot with `node --heapsnapshot-signal=SIGUSR2` to locate retained objects.",
					},
					Confidence: "High (91%)",
				}
			}
			return Diagnosis{
				Category:    CategoryStackTrace,
				Ecosystem:   "javascript",
				Problem:     "JavaScript/Node.js runtime or syntax exception occurred.",
				RootCause:   "Dereferencing `undefined`/`null`, calling a non-function, using an undeclared identifier, or parsing ESM/TS syntax without a loader.",
				Explanation: "Inspect the top application frame in the stack trace (above `node_modules` or `node:internal`) to identify the offending value or syntax mismatch.",
				Solution:    "Verify the variable initialization and module format (`type: module` vs CommonJS) at the reported line.",
				Command:     "node --check index.js",
				Alternatives: []string{
					"Run TypeScript typechecking (`npx tsc --noEmit`) if using TypeScript.",
				},
				Confidence: "Medium (85%)",
			}
		},
	},

	// 3. Python Errors
	{
		id: "python-module-not-found",
		match: func(s string) bool {
			return containsAny(s, "modulenotfounderror", "no module named", "importerror:")
		},
		build: func(s string, entities map[string]string, _ []string) Diagnosis {
			mod := "the module"
			if m := reMissingModulePy.FindStringSubmatch(s); len(m) == 2 {
				mod = m[1]
				entities["package"] = mod
			}
			return Diagnosis{
				Category:    CategoryDependency,
				Ecosystem:   "python",
				Problem:     fmt.Sprintf("Python could not import %q (ModuleNotFoundError).", mod),
				RootCause:   "The package is not installed in the active Python interpreter/virtualenv, or the wrong environment is active.",
				Explanation: "Often `pip` and `python` point to different interpreters (system vs `.venv`), or the dependency hasn't been installed yet.",
				Solution:    "Check which Python interpreter is active and install the missing package into that environment.",
				Command:     "python -m pip show " + mod,
				VerifyCmd:   "python -c \"import " + mod + "\"",
				Alternatives: []string{
					"Install the missing module: `python -m pip install " + mod + "`.",
					"Install project requirements: `python -m pip install -r requirements.txt`.",
				},
				Confidence: "High (93%)",
			}
		},
	},
	{
		id: "python-traceback",
		match: func(s string) bool {
			return containsAny(s, "traceback (most recent call last):", "syntaxerror:", "indentationerror:")
		},
		build: func(s string, _ map[string]string, _ []string) Diagnosis {
			return Diagnosis{
				Category:    CategoryStackTrace,
				Ecosystem:   "python",
				Problem:     "Python raised an unhandled exception or syntax/indentation error.",
				RootCause:   "An exception propagated uncaught, or Python detected invalid syntax/indentation.",
				Explanation: "In Python tracebacks, the root failure is at the **bottom** line, while the **last frame** before it pinpoints your failing line of code.",
				Solution:    "Inspect the bottom-most frame and exception message, or run pytest/syntax compilation.",
				Command:     "python -m py_compile",
				Alternatives: []string{
					"Run tests in verbose traceback mode: `pytest --tb=short`.",
				},
				Confidence: "Medium (86%)",
			}
		},
	},

	// 4. Go Errors
	{
		id: "go-test-failure",
		match: func(s string) bool {
			return strings.Contains(s, "--- FAIL:") || (strings.Contains(s, "FAIL\t") && strings.Contains(s, ".go:"))
		},
		build: func(s string, _ map[string]string, failedTests []string) Diagnosis {
			testList := strings.Join(limitSlice(failedTests, 5), ", ")
			if testList == "" {
				testList = "one or more Go tests"
			}
			cmd := "go test -v ./..."
			if len(failedTests) > 0 {
				cmd = "go test -v -run " + failedTests[0] + " ./..."
			}
			return Diagnosis{
				Category:    CategoryTestFailure,
				Ecosystem:   "go",
				Problem:     fmt.Sprintf("Go test failure in %s.", testList),
				RootCause:   "A test assertion failed, returned an unexpected error, or panicked during execution.",
				Explanation: "Go reported failing test target(s). Re-running the isolated test with `-v` and `-count=1` displays full assertion details without cached results.",
				Solution:    "Re-run the specific failing Go test with verbose output.",
				Command:     cmd,
				VerifyCmd:   cmd,
				Alternatives: []string{
					"Disable test cache across all packages: `go test -count=1 ./...`.",
					"Inspect recent edits with `git diff`.",
				},
				FailedTests: failedTests,
				Confidence:  "High (94%)",
			}
		},
	},
	{
		id: "go-build-error",
		match: func(s string) bool {
			return containsAny(s, "undefined:", "cannot use ", "imported and not used", "go: updates to go.mod needed", "missing go.sum entry", "no required module provides package")
		},
		build: func(s string, entities map[string]string, _ []string) Diagnosis {
			if strings.Contains(s, "go.mod") || strings.Contains(s, "go.sum") || strings.Contains(s, "no required module provides package") {
				return Diagnosis{
					Category:    CategoryDependency,
					Ecosystem:   "go",
					Problem:     "Go module manifest (`go.mod` / `go.sum`) is missing or out of sync with imports.",
					RootCause:   "Imports changed without updating `go.mod` and `go.sum` checksums.",
					Explanation: "Go verifies exact dependency versions and cryptographic checksums before building.",
					Solution:    "Synchronize module dependencies locally with `go mod tidy`.",
					Command:     "go mod tidy",
					VerifyCmd:   "go build ./...",
					Alternatives: []string{
						"Verify module cache integrity with `go mod verify`.",
					},
					Confidence: "High (95%)",
				}
			}
			sym := ""
			if m := reGoUndefined.FindStringSubmatch(s); len(m) == 2 {
				sym = m[1]
				entities["symbol"] = sym
			}
			prob := "Go compilation failed due to a type mismatch, unused import, or undefined identifier."
			if sym != "" {
				prob = fmt.Sprintf("Go compiler could not find identifier %q.", sym)
			}
			return Diagnosis{
				Category:    CategoryStackTrace,
				Ecosystem:   "go",
				Problem:     prob,
				RootCause:   "Symbol typo, unexported identifier (lowercase initial), missing import, or OS/arch build tag mismatch.",
				Explanation: "Go enforces strict compile-time typing, unused-import checks, and package-level capitalization visibility.",
				Solution:    "Verify spelling, capitalization, and imports at the reported file and line.",
				Command:     "go vet ./...",
				VerifyCmd:   "go build ./...",
				Alternatives: []string{
					"Check platform build tags if a symbol is OS-specific.",
				},
				Confidence: "High (90%)",
			}
		},
	},

	// 5. Docker Failures
	{
		id: "docker-daemon-unavailable",
		match: func(s string) bool {
			return containsAny(s, "cannot connect to the docker daemon", "is the docker daemon running", "dockerdesktoplinuxengine")
		},
		build: func(s string, _ map[string]string, _ []string) Diagnosis {
			return Diagnosis{
				Category:    CategoryDocker,
				Ecosystem:   "docker",
				Problem:     "Docker CLI cannot reach the Docker daemon socket/pipe.",
				RootCause:   "Docker Desktop / `dockerd` is not running, or your user lacks permission on `/var/run/docker.sock`.",
				Explanation: "Docker CLI communicates with the background engine over a Unix socket or Windows named pipe; if the engine is stopped, every command fails.",
				Solution:    "Start Docker Desktop (or the `docker` service) and verify with `docker info`.",
				Command:     "docker info",
				VerifyCmd:   "docker ps",
				Alternatives: []string{
					"On Linux systemd: `sudo systemctl start docker` (requires elevated privileges).",
					"If permission denied on Linux socket: `sudo usermod -aG docker $USER` and re-login.",
				},
				Confidence: "High (95%)",
			}
		},
	},
	{
		id: "docker-build-or-disk-failure",
		match: func(s string) bool {
			return containsAny(s, "copy failed:", "manifest unknown", "pull access denied", "no space left on device") && containsAny(s, "docker", "dockerfile", "buildx", "overlay2", "manifest")
		},
		build: func(s string, _ map[string]string, _ []string) Diagnosis {
			if containsAny(s, "no space left on device") {
				return Diagnosis{
					Category:    CategoryDocker,
					Ecosystem:   "docker",
					Problem:     "Docker operation ran out of disk space.",
					RootCause:   "Unused images, build cache layers, stopped containers, or volumes exhausted disk quota.",
					Explanation: "Inspect Docker disk usage first before deciding which unused artifacts are safe to prune.",
					Solution:    "Inspect Docker disk usage with `docker system df` and remove unused build cache or stopped containers.",
					Command:     "docker system df",
					VerifyCmd:   "docker system df",
					Alternatives: []string{
						"Reclaim only dangling build cache (safer than full prune): `docker builder prune`.",
					},
					Confidence: "High (92%)",
				}
			}
			return Diagnosis{
				Category:    CategoryDocker,
				Ecosystem:   "docker",
				Problem:     "Docker build or image pull failed (`COPY failed` or image manifest not found).",
				RootCause:   "A file referenced by `COPY` is excluded by `.dockerignore` or outside the build context, or the image tag/registry auth is wrong.",
				Explanation: "Docker only sees files inside the build context directory that are not excluded by `.dockerignore`.",
				Solution:    "Check `.dockerignore`, relative paths from the build context root, and image tag spelling.",
				Command:     "docker images",
				Alternatives: []string{
					"Re-authenticate to the registry with `docker login` if pulling a private image.",
				},
				Confidence: "High (90%)",
			}
		},
	},
	{
		id: "port-already-in-use",
		match: func(s string) bool {
			return reAddrInUsePort.MatchString(s)
		},
		build: func(s string, entities map[string]string, _ []string) Diagnosis {
			port := entities["port"]
			if m := reAddrInUsePort.FindStringSubmatch(s); len(m) >= 2 {
				for _, g := range m[1:] {
					if g != "" {
						port = g
						entities["port"] = port
						break
					}
				}
			}
			eco := detectEcosystemHint(s)
			cat := CategoryNetwork
			if containsAny(s, "port is already allocated", "driver failed programming external connectivity", "docker") {
				eco = "docker"
				cat = CategoryDocker
			}
			portLabel := "the requested port"
			cmd := "docker ps"
			if port != "" {
				portLabel = "port " + port
				if eco != "docker" {
					cmd = fmt.Sprintf("lsof -i :%s", port)
				}
			}
			return Diagnosis{
				Category:    cat,
				Ecosystem:   eco,
				Problem:     fmt.Sprintf("Bind failed because %s is already in use by another process or container.", portLabel),
				RootCause:   "An earlier dev server, database, or Docker container is still listening on that TCP/UDP port.",
				Explanation: "Only one process can bind a given IP:port socket at a time.",
				Solution:    fmt.Sprintf("Identify what is listening on %s and stop it or map a different host port.", portLabel),
				Command:     cmd,
				VerifyCmd:   cmd,
				Alternatives: []string{
					"On Windows PowerShell: `Get-NetTCPConnection -LocalPort <PORT>` to find the owning PID.",
					"Map your app/container to another host port (e.g., `-p 8081:8080`).",
				},
				Confidence: "High (93%)",
			}
		},
	},

	// 6. Kubernetes Failures
	{
		id: "k8s-pod-failure",
		match: func(s string) bool {
			return containsAny(s, "crashloopbackoff", "imagepullbackoff", "errimagepull", "oomkilled", "the connection to the server localhost:8080 was refused", "error from server (forbidden)")
		},
		build: func(s string, _ map[string]string, _ []string) Diagnosis {
			if containsAny(s, "imagepullbackoff", "errimagepull") {
				return Diagnosis{
					Category:    CategoryKubernetes,
					Ecosystem:   "kubernetes",
					Problem:     "Kubernetes pod failed to pull its container image (ImagePullBackOff).",
					RootCause:   "Image tag does not exist, `imagePullSecrets` are missing, or registry is unreachable.",
					Explanation: "Kubelet attempted to fetch the image specified in the pod spec and backed off after failure.",
					Solution:    "Inspect cluster/pod events to see the exact image URI and registry error.",
					Command:     "kubectl get events --sort-by=.lastTimestamp",
					VerifyCmd:   "kubectl get pods",
					Alternatives: []string{
						"Inspect the failing pod: `kubectl describe pod <POD_NAME>`.",
					},
					Confidence: "High (92%)",
				}
			}
			if containsAny(s, "localhost:8080 was refused") {
				return Diagnosis{
					Category:    CategoryKubernetes,
					Ecosystem:   "kubernetes",
					Problem:     "kubectl could not connect to a Kubernetes API server (fell back to localhost:8080).",
					RootCause:   "KUBECONFIG is unset/empty, `~/.kube/config` is missing, or the local cluster is stopped.",
					Explanation: "When kubectl finds no active cluster context, it defaults to `http://localhost:8080`.",
					Solution:    "Inspect your active kubeconfig contexts and verify cluster health.",
					Command:     "kubectl config get-contexts",
					VerifyCmd:   "kubectl cluster-info",
					Alternatives: []string{
						"Switch context: `kubectl config use-context <CONTEXT>`.",
					},
					Confidence: "High (94%)",
				}
			}
			if containsAny(s, "error from server (forbidden)") {
				return Diagnosis{
					Category:    CategoryKubernetes,
					Ecosystem:   "kubernetes",
					Problem:     "Kubernetes API rejected the operation due to RBAC permissions (Forbidden).",
					RootCause:   "Your user or ServiceAccount lacks the required Role/ClusterRole binding in this namespace.",
					Explanation: "Kubernetes RBAC enforces least-privilege permissions per verb, resource, and namespace.",
					Solution:    "Check effective permissions for the current identity with `kubectl auth can-i`.",
					Command:     "kubectl auth can-i --list",
					VerifyCmd:   "kubectl config current-context",
					Confidence:  "High (93%)",
				}
			}
			return Diagnosis{
				Category:    CategoryKubernetes,
				Ecosystem:   "kubernetes",
				Problem:     "Kubernetes container is crashing repeatedly (`CrashLoopBackOff` / `OOMKilled`).",
				RootCause:   "Application crashed on startup, lacked required config/secrets, or exceeded container memory limits.",
				Explanation: "Kubernetes restarts crashing containers with exponential backoff; checking previous container logs reveals the crash cause.",
				Solution:    "Inspect pod events and previous container logs.",
				Command:     "kubectl get pods -A",
				VerifyCmd:   "kubectl get events --sort-by=.lastTimestamp",
				Alternatives: []string{
					"Fetch crash logs: `kubectl logs <POD_NAME> --previous`.",
					"Check exit code/OOM: `kubectl describe pod <POD_NAME>`.",
				},
				Confidence: "High (90%)",
			}
		},
	},

	// 7. Database / SQL Errors
	{
		id: "sql-error",
		match: func(s string) bool {
			return containsAny(s, "password authentication failed for user", "sqlstate", "sqlite_busy", "violates unique constraint", "relation \"", "unknown database") ||
				(containsAny(s, "database \"", "does not exist") && containsAny(s, "postgres", "psql", "mysql", "sqlite", "sql", "5432", "3306"))
		},
		build: func(s string, _ map[string]string, _ []string) Diagnosis {
			return Diagnosis{
				Category:    CategoryDatabase,
				Ecosystem:   "sql",
				Problem:     "Database connection, authentication, schema, or lock error occurred.",
				RootCause:   "Database service is stopped, credentials/database name differ from config, migrations are pending, or a concurrent write holds a lock.",
				Explanation: "Verify connection settings (host, port, database name, user — without printing secrets) and confirm schema migrations have run.",
				Solution:    "Verify database service reachability and pending schema migrations.",
				Command:     "wtf doctor --network",
				Alternatives: []string{
					"For PostgreSQL: verify readiness with `pg_isready -h localhost -p 5432`.",
					"Run your project's database migration status command.",
				},
				Confidence: "Medium (87%)",
			}
		},
	},

	// 8. HTTP / Network / DNS / TLS Errors
	{
		id: "http-status-error",
		match: func(s string) bool {
			return reHTTPStatus.MatchString(s)
		},
		build: func(s string, entities map[string]string, _ []string) Diagnosis {
			code := ""
			if m := reHTTPStatus.FindStringSubmatch(s); len(m) == 2 {
				code = m[1]
				entities["http_status"] = code
			}
			cause := "Upstream server rejected or failed the HTTP request."
			sol := "Inspect request URL, headers, credentials (without logging secrets), and server logs."
			switch code {
			case "401":
				cause = "Missing, expired, or invalid authentication token/credentials."
				sol = "Verify API token/credentials and `Authorization` header format."
			case "403":
				cause = "Authenticated caller lacks permission/scopes for the resource (or WAF/IP rule blocked it)."
				sol = "Verify token scopes, RBAC role, or resource ownership."
			case "404":
				cause = "The endpoint URL path, route, or resource ID does not exist."
				sol = "Check API base URL, version prefix (e.g. `/v1`), and HTTP method."
			case "429":
				cause = "Rate limit exceeded on the upstream API."
				sol = "Implement exponential backoff respecting `Retry-After` headers."
			case "500", "502", "503", "504":
				cause = "Upstream service crashed, returned an invalid gateway response, is overloaded, or timed out."
				sol = "Check upstream service health/logs and retry with bounded backoff."
			}
			return Diagnosis{
				Category:    CategoryNetwork,
				Ecosystem:   "http",
				Problem:     fmt.Sprintf("HTTP request failed with status %s.", code),
				RootCause:   cause,
				Explanation: "HTTP 4xx codes indicate client request/auth/route issues; 5xx codes indicate upstream server/gateway failures.",
				Solution:    sol,
				Command:     "wtf doctor --network",
				Confidence:  "High (90%)",
			}
		},
	},
	{
		id: "network-dns-tls",
		match: func(s string) bool {
			return containsAny(s, "enotfound", "no such host", "econnrefused", "etimedout", "x509: certificate", "unable_to_verify_leaf_signature", "dial tcp")
		},
		build: func(s string, _ map[string]string, _ []string) Diagnosis {
			if containsAny(s, "enotfound", "no such host") {
				return Diagnosis{
					Category:    CategoryNetwork,
					Ecosystem:   "network",
					Problem:     "DNS hostname resolution failed (ENOTFOUND / no such host).",
					RootCause:   "The hostname has a typo, VPN/corporate DNS is disconnected, or local DNS resolution failed.",
					Explanation: "The OS resolver could not map the target domain name to an IP address before initiating TCP.",
					Solution:    "Verify DNS lookup and proxy environment settings with `wtf doctor --network`.",
					Command:     "wtf doctor --network",
					VerifyCmd:   "wtf doctor --network",
					Alternatives: []string{
						"Check `HTTP_PROXY` / `HTTPS_PROXY` environment variables for typos.",
						"Test resolution directly: `nslookup github.com`.",
					},
					Confidence: "High (91%)",
				}
			}
			if containsAny(s, "x509:", "unable_to_verify_leaf_signature", "certificate") {
				return Diagnosis{
					Category:    CategoryNetwork,
					Ecosystem:   "tls",
					Problem:     "TLS certificate verification failed.",
					RootCause:   "Self-signed/corporate proxy root CA is not trusted, certificate expired, or system clock is skewed.",
					Explanation: "The client rejected the server's TLS certificate chain to protect against interception.",
					Solution:    "Trust your organization's root CA bundle (`SSL_CERT_FILE` / `NODE_EXTRA_CA_CERTS`) instead of disabling TLS verification.",
					Command:     "date",
					Alternatives: []string{
						"Set `NODE_EXTRA_CA_CERTS=/path/to/corp-ca.pem` for Node/npm.",
						"Set `SSL_CERT_FILE=/path/to/ca-bundle.crt` for Go/Python/curl.",
					},
					Confidence: "High (89%)",
				}
			}
			return Diagnosis{
				Category:    CategoryNetwork,
				Ecosystem:   "network",
				Problem:     "TCP connection refused or timed out reaching remote/local service.",
				RootCause:   "Target server/daemon is not listening on the requested port, firewall blocked traffic, or host/port config is wrong.",
				Explanation: "`ECONNREFUSED` means nothing is listening on that port. `ETIMEDOUT` usually means packet drop or firewall.",
				Solution:    "Confirm the target service is running and listening on the expected host/port.",
				Command:     "wtf doctor --network",
				VerifyCmd:   "wtf doctor --network",
				Confidence:  "High (88%)",
			}
		},
	},

	// 9. Shell / OS / Permission / PowerShell / Zsh / Bash / Linux / macOS / Windows Errors
	{
		id: "powershell-execution-policy",
		match: func(s string) bool {
			return containsAny(s, "running scripts is disabled on this system", "execution of scripts is disabled on this system", "about_execution_policies")
		},
		build: func(s string, _ map[string]string, _ []string) Diagnosis {
			return Diagnosis{
				Category:    CategoryShell,
				Ecosystem:   "powershell",
				Problem:     "PowerShell blocked script execution due to the current ExecutionPolicy.",
				RootCause:   "Windows PowerShell defaults to `Restricted` on some systems, preventing `.ps1` scripts (like npm/venv activation) from running.",
				Explanation: "Setting `CurrentUser` to `RemoteSigned` allows local scripts while still requiring signatures for downloaded scripts.",
				Solution:    "Inspect current execution policy and set `CurrentUser` scope to `RemoteSigned`.",
				Command:     "Get-ExecutionPolicy -List",
				VerifyCmd:   "Get-ExecutionPolicy -Scope CurrentUser",
				Alternatives: []string{
					"Update policy for current user (no admin needed): `Set-ExecutionPolicy -Scope CurrentUser -ExecutionPolicy RemoteSigned`.",
					"Bypass for one script only: `powershell -ExecutionPolicy Bypass -File script.ps1`.",
				},
				Confidence: "High (96%)",
			}
		},
	},
	{
		id: "native-library-missing",
		match: func(s string) bool {
			return containsAny(s, "dyld: library not loaded", "error while loading shared libraries")
		},
		build: func(s string, _ map[string]string, _ []string) Diagnosis {
			return Diagnosis{
				Category:    CategoryEnvironment,
				Ecosystem:   "os",
				Problem:     "Dynamic linker failed to load a required native shared library (`.dylib` / `.so`).",
				RootCause:   "A system library is missing, moved after an OS/Homebrew upgrade, or built for the wrong CPU architecture.",
				Explanation: "Binaries dynamically linked against system C/native libraries fail at startup when `DYLD_LIBRARY_PATH` / `LD_LIBRARY_PATH` or package links are broken.",
				Solution:    "Reinstall or relink the affected package or verify installed shared libraries.",
				Command:     "wtf doctor --env",
				Alternatives: []string{
					"On macOS Homebrew: `brew doctor` or `brew reinstall <package>`.",
					"On Linux: `ldd <binary>` and `sudo ldconfig`.",
				},
				Confidence: "High (89%)",
			}
		},
	},
	{
		id: "command-not-found",
		match: func(s string) bool {
			return containsAny(s, "command not found", "is not recognized as an internal or external command", "is not recognized as the name of a cmdlet")
		},
		build: func(s string, entities map[string]string, _ []string) Diagnosis {
			bin := "the requested binary"
			if m := reCmdNotFound.FindStringSubmatch(s); len(m) > 1 {
				for _, g := range m[1:] {
					g = strings.TrimSpace(g)
					if g != "" {
						bin = g
						entities["command"] = bin
						break
					}
				}
			}
			return Diagnosis{
				Category:    CategoryShell,
				Ecosystem:   "shell",
				Problem:     fmt.Sprintf("Executable %q could not be found in your PATH.", bin),
				RootCause:   "The tool is not installed, or its bin directory is not added to the current shell `PATH`.",
				Explanation: "Shells (Bash, Zsh, PowerShell, cmd) search directories in `PATH` left to right (exit code 127 on POSIX).",
				Solution:    "Verify whether the tool is installed and inspect your PATH configuration.",
				Command:     "wtf doctor --env",
				VerifyCmd:   "wtf doctor --env",
				Alternatives: []string{
					"Reload shell profile (`source ~/.zshrc`, `source ~/.bashrc`, or `. $PROFILE`) after installing a tool.",
				},
				Confidence: "High (91%)",
			}
		},
	},
	{
		id: "permission-denied",
		match: func(s string) bool {
			return containsAny(s, "permission denied", "eacces:", "access is denied")
		},
		build: func(s string, _ map[string]string, _ []string) Diagnosis {
			return Diagnosis{
				Category:    CategoryEnvironment,
				Ecosystem:   "os",
				Problem:     "Operation failed due to insufficient filesystem or OS permissions (EACCES / Permission denied).",
				RootCause:   "The current user lacks read/write/execute permission on the target file, directory, socket, or prefix.",
				Explanation: "Avoid blindly running `chmod 777` or `sudo npm install`. Fix ownership, mark scripts executable (`chmod +x`), or configure a user-local prefix.",
				Solution:    "Inspect permissions on the target path or configure a user-writable directory instead of global system paths.",
				Command:     "ls -la",
				Alternatives: []string{
					"For an executable script: `chmod +x <script>`.",
					"For npm global installs: configure a user prefix (`npm config set prefix ~/.npm-global`).",
				},
				Confidence: "Medium (87%)",
			}
		},
	},
}
