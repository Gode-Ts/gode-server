// Package workspace validates and schedules the packages in a local Gode build.
package workspace

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Package struct {
	Name      string   `json:"name"`
	Dir       string   `json:"dir"`
	DependsOn []string `json:"dependsOn"`
	Config    string   `json:"config,omitempty"` // GoPress/GoNext app configuration
	Entry     string   `json:"entry,omitempty"`  // Gode TypeScript library, relative to Dir
}

type Manifest struct {
	Packages []Package `json:"packages"`
}

func Load(path string) (Manifest, error) {
	var m Manifest
	f, err := os.Open(path)
	if err != nil {
		return m, err
	}
	defer f.Close()
	decoder := json.NewDecoder(f)
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&m); err != nil {
		return m, err
	}
	if err = decoder.Decode(new(any)); err != io.EOF {
		return m, fmt.Errorf("expected one JSON object in %s", path)
	}
	return m, nil
}

// Plan validates the whole graph, even when only one package was changed.
// It returns changed packages and their transitive consumers in dependency order.
// Shared TS sources are compiled again by each selected app that includes them.
func (m Manifest) Plan(changed []string) ([]Package, error) {
	if len(m.Packages) == 0 {
		return nil, fmt.Errorf("workspace has no packages")
	}
	byName := map[string]Package{}
	dirs := map[string]string{}
	for _, p := range m.Packages {
		if strings.TrimSpace(p.Name) == "" || !filepath.IsLocal(p.Dir) {
			return nil, fmt.Errorf("package requires a name and workspace-local dir: %q", p.Name)
		}
		if _, ok := byName[p.Name]; ok {
			return nil, fmt.Errorf("duplicate package %q", p.Name)
		}
		dir := filepath.Clean(p.Dir)
		if other, ok := dirs[dir]; ok {
			return nil, fmt.Errorf("packages %q and %q share dir %s", p.Name, other, dir)
		}
		if p.Config != "" && p.Entry != "" {
			return nil, fmt.Errorf("%s: specify config or entry", p.Name)
		}
		for _, path := range []string{p.Config, p.Entry} {
			if path != "" && !filepath.IsLocal(path) {
				return nil, fmt.Errorf("%s: path outside package: %s", p.Name, path)
			}
		}
		dirs[dir] = p.Name
		byName[p.Name] = p
	}

	done, visiting := map[string]bool{}, map[string]bool{}
	selected := map[string]bool{}
	for _, name := range changed {
		if _, ok := byName[name]; !ok {
			return nil, fmt.Errorf("unknown changed package %q", name)
		}
		selected[name] = true
	}
	var plan []Package
	var visit func(string, []string) error
	visit = func(name string, stack []string) error {
		if visiting[name] {
			return fmt.Errorf("dependency cycle: %s", strings.Join(append(stack, name), " -> "))
		}
		if done[name] {
			return nil
		}
		visiting[name] = true
		p := byName[name]
		for _, d := range p.DependsOn {
			if _, ok := byName[d]; !ok {
				return fmt.Errorf("%s: missing dependency %q", name, d)
			}
			if err := visit(d, append(stack, name)); err != nil {
				return err
			}
			if selected[d] {
				selected[name] = true
			}
		}
		visiting[name] = false
		done[name] = true
		if len(changed) == 0 || selected[name] {
			plan = append(plan, p)
		}
		return nil
	}
	names := make([]string, 0, len(byName))
	for name := range byName {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := visit(name, nil); err != nil {
			return nil, err
		}
	}
	return plan, nil
}

// ChangedPackages maps paths (including deleted files) to the most specific
// declared package. Changes outside the packages, such as a root lockfile or
// toolchain configuration, require a full rebuild.
func (m Manifest) ChangedPackages(paths, named []string) ([]string, error) {
	changed := append([]string(nil), named...)
	full := false
	for _, path := range paths {
		if !filepath.IsLocal(path) {
			return nil, fmt.Errorf("changed file must be workspace-relative: %q", path)
		}
		var owner string
		depth := -1
		for _, p := range m.Packages {
			dir := filepath.Clean(p.Dir)
			rel, err := filepath.Rel(dir, path)
			if err == nil && filepath.IsLocal(rel) && len(dir) > depth {
				depth, owner = len(dir), p.Name
			}
		}
		if owner == "" {
			full = true
		} else {
			changed = append(changed, owner)
		}
	}
	if full {
		// A typo in an explicit package must still yield a diagnostic.
		if len(named) > 0 {
			if _, err := m.Plan(named); err != nil {
				return nil, err
			}
		}
		return nil, nil
	}
	return changed, nil
}

// NativeDependencies returns transitive libraries once, in dependency order.
// Input-only JavaScript packages remain under the package manager's control.
func (m Manifest) NativeDependencies(target Package) []Package {
	byName := make(map[string]Package, len(m.Packages))
	for _, p := range m.Packages {
		byName[p.Name] = p
	}
	seen := map[string]bool{}
	var libs []Package
	var add func(string)
	add = func(name string) {
		if seen[name] {
			return
		}
		seen[name] = true
		p := byName[name]
		for _, d := range p.DependsOn {
			add(d)
		}
		if p.Entry != "" {
			libs = append(libs, p)
		}
	}
	for _, d := range target.DependsOn {
		add(d)
	}
	return libs
}
