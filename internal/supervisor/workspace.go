package supervisor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// WorkspaceRoot is the directory of the workspace that holds dir: the
// nearest one with a pnpm-workspace.yaml or a package.json listing
// "workspaces". "" when dir is not in one.
func WorkspaceRoot(dir string) string {
	dir, _ = filepath.Abs(dir)
	for {
		if _, err := os.Stat(filepath.Join(dir, "pnpm-workspace.yaml")); err == nil {
			return dir
		}
		var pkg struct {
			Workspaces json.RawMessage `json:"workspaces"`
		}
		if data, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil && json.Unmarshal(data, &pkg) == nil && len(pkg.Workspaces) > 0 {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// WorkspacePackages are the directories of the workspace packages the
// package in appDir depends on, directly or through one another: those
// its node_modules links to inside the workspace, which godec compiles
// with the app. gode dev watches them.
func WorkspacePackages(appDir string) []string {
	root := WorkspaceRoot(appDir)
	if root == "" {
		return nil
	}
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	seen := map[string]bool{}
	var out []string
	var visit func(dir string)
	visit = func(dir string) {
		data, err := os.ReadFile(filepath.Join(dir, "package.json"))
		if err != nil {
			return
		}
		var pkg struct {
			Dependencies    map[string]string `json:"dependencies"`
			DevDependencies map[string]string `json:"devDependencies"`
		}
		if json.Unmarshal(data, &pkg) != nil {
			return
		}
		names := make([]string, 0, len(pkg.Dependencies)+len(pkg.DevDependencies))
		for name := range pkg.Dependencies {
			names = append(names, name)
		}
		for name := range pkg.DevDependencies {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			real := linkedPackage(dir, root, name)
			if real == "" || seen[real] {
				continue
			}
			seen[real] = true
			out = append(out, real)
			visit(real)
		}
	}
	visit(appDir)
	return out
}

// linkedPackage is where the dependency name of the package in dir lives,
// when that is inside the workspace root and not in a node_modules.
func linkedPackage(dir, root, name string) string {
	for d := dir; ; d = filepath.Dir(d) {
		link := filepath.Join(d, "node_modules", filepath.FromSlash(name))
		if _, err := os.Lstat(link); err == nil {
			real, err := filepath.EvalSymlinks(link)
			if err != nil {
				return ""
			}
			rel, err := filepath.Rel(root, real)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return ""
			}
			for _, part := range strings.Split(rel, string(filepath.Separator)) {
				if part == "node_modules" {
					return ""
				}
			}
			return real
		}
		if d == root || filepath.Dir(d) == d {
			return ""
		}
	}
}

// WorkspaceApps are the gode.json files of the workspace's packages under
// root, apps/api/gode.json and the like, sorted.
func WorkspaceApps(root string) []string {
	var out []string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case "node_modules", ".git", ".gode", "dist":
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == "gode.json" && filepath.Dir(path) != root {
			if _, err := os.Stat(filepath.Join(filepath.Dir(path), "package.json")); err == nil {
				out = append(out, path)
			}
		}
		return nil
	})
	sort.Strings(out)
	return out
}
