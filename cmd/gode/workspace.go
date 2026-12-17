package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/Gode-Ts/gode-server/internal/builder"
	"github.com/Gode-Ts/gode-server/internal/compiler"
	"github.com/Gode-Ts/gode-server/internal/workspace"
)

func runWorkspace(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "build" {
		fmt.Fprintln(stderr, "usage: gode workspace build [--manifest gode.workspace.json] [--changed package] [--plan]")
		return 2
	}
	fs := flag.NewFlagSet("workspace build", flag.ContinueOnError)
	fs.SetOutput(stderr)
	manifest := fs.String("manifest", "gode.workspace.json", "workspace manifest")
	compilerPath := fs.String("compiler", "", "godec executable")
	dry := fs.Bool("plan", false, "print the build order")
	var changed, paths []string
	fs.Func("changed-file", "changed workspace-relative path (repeatable)", func(s string) error { paths = append(paths, s); return nil })
	fs.Func("changed", "changed package (repeatable)", func(s string) error { changed = append(changed, s); return nil })
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(stderr, "unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	m, err := workspace.Load(*manifest)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	changed, err = m.ChangedPackages(paths, changed)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	plan, err := m.Plan(changed)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	root, err := filepath.Abs(filepath.Dir(*manifest))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	for _, p := range plan {
		fmt.Fprintln(stdout, p.Name)
		if *dry {
			continue
		}
		var deps []builder.SourceDependency
		for _, lib := range m.NativeDependencies(p) {
			deps = append(deps, builder.SourceDependency{Name: lib.Name, Entry: filepath.Join(root, lib.Dir, lib.Entry)})
		}
		if err := buildWorkspacePackage(context.Background(), root, p, deps, *compilerPath, stdout, stderr); err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", p.Name, err)
			return 1
		}
	}
	return 0
}

func buildWorkspacePackage(ctx context.Context, root string, p workspace.Package, deps []builder.SourceDependency, godec string, stdout, stderr io.Writer) error {
	dir := filepath.Join(root, p.Dir)
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	if p.Config != "" {
		result, err := builder.Build(ctx, builder.Options{ConfigPath: filepath.Join(dir, p.Config), Compiler: godec, SourceDependencies: deps})
		if err != nil {
			return err
		}
		// Each successful workspace build owns a new temporary wrapper. The binary
		// is already in the application output directory. Failed builds retain diagnostics.
		return os.RemoveAll(result.WorkDir)
	}
	if p.Entry == "" {
		// Input-only packages (e.g. JS handled by pnpm) build inside their consumers.
		return nil
	}
	c, err := compiler.Resolve(compiler.ResolveOptions{Explicit: godec, RootDir: dir})
	if err != nil {
		return err
	}
	// Library fixtures emit Go through the same compiler the app builder uses.
	entry := filepath.Join(dir, p.Entry)
	if len(deps) > 0 {
		tmp, err := os.MkdirTemp("", "gode-workspace-src-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		if err := builder.StageSources(entry, tmp, deps); err != nil {
			return err
		}
		entry = tmp
	}
	cmd := exec.CommandContext(ctx, c.Command, c.ArgsFor("compile", entry, "--npm-root", dir, "--out", filepath.Join(dir, ".gode", "lib"), "--package", "lib")...)
	cmd.Dir = c.Dir
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}
