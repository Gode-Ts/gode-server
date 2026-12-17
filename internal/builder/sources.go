package builder

import (
	"fmt"
	"os"
	"path/filepath"
)

// SourceDependency mounts a declared native library at @/workspace/<Name>.
type SourceDependency struct {
	Name  string
	Entry string
}

// StageSources constructs one compiler input tree out of the package and its
// dependencies, keeping package sources and installed JS modules untouched.
func StageSources(entry, dest string, deps []SourceDependency) error {
	if err := copyDir(entry, dest); err != nil {
		return err
	}
	for _, d := range deps {
		if !filepath.IsLocal(d.Name) || filepath.Clean(d.Name) != d.Name || d.Name == "." {
			return fmt.Errorf("invalid native library name %q", d.Name)
		}
		target := filepath.Join(dest, "workspace", d.Name)
		if _, err := os.Lstat(target); err == nil {
			return fmt.Errorf("workspace source mount %q conflicts with local sources", d.Name)
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := copyDir(d.Entry, target); err != nil {
			return fmt.Errorf("source dependency %s: %w", d.Name, err)
		}
	}
	return nil
}
