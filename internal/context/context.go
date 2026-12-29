package projctx

import (
	"context"

	"github.com/wtf-cli/wtf-cli/internal/privacy"
	"github.com/wtf-cli/wtf-cli/internal/project"
)

// Info summarizes safe, non-sensitive metadata about the current working directory.
type Info struct {
	WorkDir        string
	Languages      []string
	PackageManager string
	GitBranch      string
	GitStatusShort string
	ConfigFiles    []string
}

// IsSensitivePath delegates to the central Privacy Shield sensitive-file detector.
func IsSensitivePath(name string) bool {
	return privacy.IsSensitiveFile(name)
}

// Inspect gathers lightweight, privacy-safe project metadata from dir.
func Inspect(dir string) Info {
	c := project.Inspect(context.Background(), dir)
	pm := ""
	if len(c.PackageManagers) > 0 {
		pm = c.PackageManagers[0]
	}
	return Info{
		WorkDir:        c.RootDir,
		Languages:      c.Languages,
		PackageManager: pm,
		GitBranch:      c.GitBranch,
		GitStatusShort: c.GitStatusShort,
		ConfigFiles:    c.ConfigFiles,
	}
}

// Format returns a compact, prompt-ready summary of the project context.
func (i Info) Format() string {
	var pms []string
	if i.PackageManager != "" {
		pms = []string{i.PackageManager}
	}
	return (project.Context{
		RootDir:         i.WorkDir,
		Languages:       i.Languages,
		PackageManagers: pms,
		GitBranch:       i.GitBranch,
		GitDirty:        i.GitStatusShort != "",
		GitStatusShort:  i.GitStatusShort,
		ConfigFiles:     i.ConfigFiles,
	}).Summary()
}
