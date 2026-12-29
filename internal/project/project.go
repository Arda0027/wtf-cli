package project

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/wtf-cli/wtf-cli/internal/privacy"
)

const (
	maxInspectFiles = 150
	maxInspectDepth = 3
	maxDiffBytes    = 16 * 1024
)

// Context captures safe, bounded metadata about the current working directory.
type Context struct {
	RootDir         string
	Languages       []string
	PackageManagers []string
	GitBranch       string
	GitDirty        bool
	GitStatusShort  string
	ConfigFiles     []string
	SensitiveFiles  []string
}

var skipDirs = map[string]bool{
	".git":         true,
	"node_modules": true,
	"vendor":       true,
	"dist":         true,
	"build":        true,
	"target":       true,
	".venv":        true,
	"venv":         true,
	"__pycache__":  true,
	".next":        true,
}

// Inspect inspects bounded, non-sensitive project structure in rootDir.
// It never uploads files and strictly respects .gitignore and privacy exclusions.
func Inspect(ctx context.Context, rootDir string) Context {
	if rootDir == "" {
		if wd, err := os.Getwd(); err == nil {
			rootDir = wd
		}
	}

	c := Context{RootDir: rootDir}
	if rootDir == "" {
		return c
	}

	ignorePatterns := loadGitignorePatterns(rootDir)

	langSet := make(map[string]bool)
	pmSet := make(map[string]bool)
	visited := 0

	_ = filepath.WalkDir(rootDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			return nil
		}
		rel, rerr := filepath.Rel(rootDir, path)
		if rerr != nil || rel == "." {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		depth := strings.Count(relSlash, "/") + 1

		if d.IsDir() {
			if skipDirs[strings.ToLower(d.Name())] || depth > maxInspectDepth || matchesGitignore(relSlash, true, ignorePatterns) {
				return filepath.SkipDir
			}
			return nil
		}

		if visited >= maxInspectFiles {
			return filepath.SkipAll
		}
		visited++

		if matchesGitignore(relSlash, false, ignorePatterns) {
			return nil
		}
		if privacy.IsSensitiveFile(relSlash) {
			c.SensitiveFiles = append(c.SensitiveFiles, relSlash)
			return nil
		}

		name := strings.ToLower(d.Name())
		ext := strings.ToLower(filepath.Ext(name))

		switch ext {
		case ".go":
			langSet["Go"] = true
		case ".py":
			langSet["Python"] = true
		case ".js", ".mjs", ".cjs":
			langSet["JavaScript"] = true
		case ".ts", ".tsx":
			langSet["TypeScript"] = true
		case ".rs":
			langSet["Rust"] = true
		case ".sql":
			langSet["SQL"] = true
		}

		switch name {
		case "go.mod":
			langSet["Go"] = true
			pmSet["go modules"] = true
			c.ConfigFiles = append(c.ConfigFiles, relSlash)
		case "package.json":
			langSet["JavaScript/Node.js"] = true
			c.ConfigFiles = append(c.ConfigFiles, relSlash)
		case "package-lock.json":
			pmSet["npm"] = true
			c.ConfigFiles = append(c.ConfigFiles, relSlash)
		case "pnpm-lock.yaml":
			pmSet["pnpm"] = true
			c.ConfigFiles = append(c.ConfigFiles, relSlash)
		case "yarn.lock":
			pmSet["yarn"] = true
			c.ConfigFiles = append(c.ConfigFiles, relSlash)
		case "requirements.txt", "pyproject.toml", "pipfile":
			langSet["Python"] = true
			pmSet["pip"] = true
			c.ConfigFiles = append(c.ConfigFiles, relSlash)
		case "dockerfile", "docker-compose.yml", "docker-compose.yaml", "compose.yaml":
			pmSet["docker"] = true
			c.ConfigFiles = append(c.ConfigFiles, relSlash)
		case "makefile", "justfile":
			c.ConfigFiles = append(c.ConfigFiles, relSlash)
		}
		return nil
	})

	c.Languages = sortedKeys(langSet)
	c.PackageManagers = sortedKeys(pmSet)
	c.GitBranch, c.GitDirty, c.GitStatusShort = inspectGit(ctx, rootDir)

	return c
}

// Summary returns a sanitized compact description suitable for AI context or display.
func (c Context) Summary() string {
	var parts []string
	if len(c.Languages) > 0 {
		parts = append(parts, "Languages: "+strings.Join(c.Languages, ", "))
	}
	if len(c.PackageManagers) > 0 {
		parts = append(parts, "Package managers: "+strings.Join(c.PackageManagers, ", "))
	}
	if c.GitBranch != "" {
		state := "clean"
		if c.GitDirty {
			state = "dirty"
		}
		parts = append(parts, fmt.Sprintf("Git branch: %s (%s)", c.GitBranch, state))
	}
	if len(c.ConfigFiles) > 0 {
		files := c.ConfigFiles
		if len(files) > 8 {
			files = files[:8]
		}
		parts = append(parts, "Detected manifests: "+strings.Join(files, ", "))
	}
	if c.GitStatusShort != "" {
		parts = append(parts, "Git status:\n"+privacy.Sanitize(c.GitStatusShort).Sanitized)
	}
	return strings.Join(parts, "\n")
}

// ReadGitDiff extracts a bounded, sanitized diff from the local Git repository for code review.
func ReadGitDiff(ctx context.Context, rootDir string, staged bool) (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", fmt.Errorf("git executable not found in PATH")
	}
	dCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	args := []string{"diff", "--no-color"}
	if staged {
		args = append(args, "--cached")
	}
	cmd := exec.CommandContext(dCtx, "git", args...)
	if rootDir != "" {
		cmd.Dir = rootDir
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git diff failed: %s", strings.TrimSpace(errBuf.String()))
	}

	raw := out.String()
	if strings.TrimSpace(raw) == "" && !staged {
		// Fall back to staged diff if unstaged diff is empty
		return ReadGitDiff(ctx, rootDir, true)
	}
	if len(raw) > maxDiffBytes {
		raw = raw[:maxDiffBytes] + "\n... [diff truncated at 16 KB]"
	}
	return privacy.Sanitize(raw).Sanitized, nil
}

func inspectGit(ctx context.Context, rootDir string) (branch string, dirty bool, statusShort string) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", false, ""
	}
	gCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	bCmd := exec.CommandContext(gCtx, "git", "rev-parse", "--abbrev-ref", "HEAD")
	bCmd.Dir = rootDir
	if out, err := bCmd.Output(); err == nil {
		branch = strings.TrimSpace(string(out))
	} else {
		return "", false, ""
	}

	sCmd := exec.CommandContext(gCtx, "git", "status", "--short")
	sCmd.Dir = rootDir
	if out, err := sCmd.Output(); err == nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		var clean []string
		for _, l := range lines {
			if strings.TrimSpace(l) != "" {
				// Never leak sensitive filenames in status
				fields := strings.Fields(l)
				if len(fields) >= 2 && privacy.IsSensitiveFile(fields[len(fields)-1]) {
					clean = append(clean, fields[0]+" [SENSITIVE_FILE_OMITTED]")
				} else {
					clean = append(clean, l)
				}
			}
		}
		dirty = len(clean) > 0
		if len(clean) > 15 {
			clean = append(clean[:15], "... [more changed files]")
		}
		statusShort = strings.Join(clean, "\n")
	}
	return branch, dirty, statusShort
}

func loadGitignorePatterns(rootDir string) []string {
	data, err := os.ReadFile(filepath.Join(rootDir, ".gitignore"))
	if err != nil {
		return nil
	}
	var pats []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") {
			continue
		}
		pats = append(pats, strings.TrimPrefix(line, "/"))
	}
	return pats
}

func matchesGitignore(relSlash string, isDir bool, patterns []string) bool {
	base := filepath.Base(relSlash)
	for _, p := range patterns {
		clean := strings.TrimSuffix(p, "/")
		if strings.HasSuffix(p, "/") && !isDir {
			continue
		}
		if clean == relSlash || clean == base {
			return true
		}
		if matched, err := filepath.Match(clean, base); err == nil && matched {
			return true
		}
		if matched, err := filepath.Match(clean, relSlash); err == nil && matched {
			return true
		}
	}
	return false
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
