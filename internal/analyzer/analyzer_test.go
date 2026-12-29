package analyzer

import (
	"strings"
	"testing"
)

func TestAnalyzeDeterministicRules(t *testing.T) {
	cases := []struct {
		name string
		text string
		cat  Category
	}{
		{"go undefined", "main.go:10:2: undefined: fmt.PrintLn", CategoryStackTrace},
		{"go test failure", "--- FAIL: TestAuth (0.01s)\n    auth_test.go:12: fail", CategoryTestFailure},
		{"python mod", "ModuleNotFoundError: No module named 'requests'", CategoryDependency},
		{"npm eresolve", "npm ERR! ERESOLVE unable to resolve dependency tree", CategoryDependency},
		{"pnpm lockfile", "ERR_PNPM_OUTDATED_LOCKFILE Cannot install with frozen-lockfile", CategoryDependency},
		{"git conflict", "CONFLICT (content): Merge conflict in README.md", CategoryGitConflict},
		{"docker daemon", "Cannot connect to the Docker daemon at unix:///var/run/docker.sock", CategoryDocker},
		{"docker port", "Bind for 0.0.0.0:8080 failed: port is already allocated", CategoryDocker},
		{"k8s imagepull", "pod/web-1 0/1 ImagePullBackOff", CategoryKubernetes},
		{"sql error", "FATAL: password authentication failed for user \"app\" (SQLSTATE 28P01)", CategoryDatabase},
		{"http 429", "HTTP/1.1 429 Too Many Requests", CategoryNetwork},
		{"dns enotfound", "Error: getaddrinfo ENOTFOUND api.example.com", CategoryNetwork},
		{"powershell policy", "execution of scripts is disabled on this system", CategoryShell},
		{"zsh command not found", "zsh: command not found: kubectl", CategoryShell},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := Analyze(tc.text)
			if !d.Matched {
				t.Fatalf("expected deterministic match for %q", tc.text)
			}
			if d.Category != tc.cat {
				t.Fatalf("expected category %s, got %s (rule=%s)", tc.cat, d.Category, d.RuleID)
			}
		})
	}
}

func TestReadBoundedPreservesTail(t *testing.T) {
	long := strings.Repeat("INFO building...\n", 500) + "FATAL: out of memory at line 999"
	out, truncated, err := ReadBounded(strings.NewReader(long), 2048)
	if err != nil {
		t.Fatalf("ReadBounded failed: %v", err)
	}
	if !truncated {
		t.Fatal("expected truncated=true")
	}
	if !strings.Contains(out, "FATAL: out of memory at line 999") {
		t.Fatal("expected tail error to be preserved")
	}
}

func TestDetectPatterns(t *testing.T) {
	matches := DetectPatterns("CONFLICT (content): Merge conflict in main.go")
	if len(matches) == 0 {
		t.Fatal("expected at least one pattern match")
	}
}
