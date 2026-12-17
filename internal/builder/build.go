package builder

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Gode-Ts/gode-server/internal/compiler"
	"github.com/Gode-Ts/gode-server/internal/config"
)

type Options struct {
	SourceDependencies []SourceDependency
	ConfigPath         string
	Output             string
	Compiler           string
	RootDir            string
	Host               string
	Port               int
}

type Result struct {
	BinaryPath string
	WorkDir    string
	WrapperDir string
}

func Build(ctx context.Context, opts Options) (Result, error) {
	cfg, err := config.Load(opts.ConfigPath)
	if err != nil {
		return Result{}, err
	}
	if opts.RootDir != "" {
		cfg.RootDir = opts.RootDir
	}
	if opts.Host != "" {
		cfg.Server.Host = opts.Host
	}
	if opts.Port != 0 {
		cfg.Server.Port = opts.Port
	}
	resolved, err := compiler.Resolve(compiler.ResolveOptions{Explicit: opts.Compiler, RootDir: cfg.RootDir})
	if err != nil {
		return Result{}, err
	}
	workDir, srcDir, wrapperDir, err := prepare(ctx, cfg, resolved, buildID(cfg), opts.SourceDependencies)
	if err != nil {
		return Result{}, err
	}
	output := buildOutputPath(cfg, opts.Output)
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		return Result{}, err
	}
	if err := goBuild(ctx, cfg, wrapperDir, srcDir, output); err != nil {
		return Result{}, err
	}
	return Result{BinaryPath: output, WorkDir: workDir, WrapperDir: wrapperDir}, nil
}

// prepare copies the TypeScript sources into a fresh work directory, compiles
// them with godec and writes the Go wrapper module next to the generated code.
func prepare(ctx context.Context, cfg config.Config, resolved compiler.Command, id string, deps []SourceDependency) (workDir, srcDir, wrapperDir string, err error) {
	workRoot := cfg.Abs(cfg.Build.WorkDir)
	if err := os.MkdirAll(workRoot, 0o755); err != nil {
		return "", "", "", err
	}
	workDir = filepath.Join(workRoot, id)
	srcDir = filepath.Join(workDir, "src")
	wrapperDir = filepath.Join(workDir, "wrapper")
	if err := os.RemoveAll(workDir); err != nil {
		return "", "", "", err
	}
	if err := StageSources(cfg.Abs(cfg.Entry), srcDir, deps); err != nil {
		return "", "", "", err
	}
	if err := os.WriteFile(filepath.Join(srcDir, "gode_prelude.ts"), []byte(GeneratePrelude(cfg)), 0o644); err != nil {
		return "", "", "", err
	}
	if err := os.MkdirAll(wrapperDir, 0o755); err != nil {
		return "", "", "", err
	}
	if err := runCommand(ctx, resolved, "check", srcDir, "--config", cfg.Path, "--format", "json"); err != nil {
		if d, ok := asDiagnostics(err, srcDir, entryDisplayDir(cfg)); ok {
			return "", "", "", d
		}
		return "", "", "", err
	}
	if err := runCommand(ctx, resolved, "compile", srcDir, "--config", cfg.Path, "--out", wrapperDir, "--package", "main"); err != nil {
		return "", "", "", err
	}
	wrapper, err := GenerateWrapper(cfg, cfg.Server.Host, cfg.Server.Port)
	if err != nil {
		return "", "", "", err
	}
	if err := os.WriteFile(filepath.Join(wrapperDir, "main.go"), []byte(wrapper), 0o644); err != nil {
		return "", "", "", err
	}
	framework := cfg.Framework
	if cfg.GopressBased() {
		framework = "gopress"
	}
	gomod := GenerateWorkerGoMod(wrapperDir, cfg.RootDir, framework)
	if manifest, err := os.ReadFile(filepath.Join(wrapperDir, "gode_npm.json")); err == nil {
		// godec bundled npm packages; the Go side needs their JavaScript
		// engine.
		if gomod, err = AddNPMRequires(gomod, manifest); err != nil {
			return "", "", "", err
		}
	}
	if err := os.WriteFile(filepath.Join(wrapperDir, "go.mod"), []byte(gomod), 0o644); err != nil {
		return "", "", "", err
	}
	return workDir, srcDir, wrapperDir, nil
}

// goBuild compiles the wrapper module. When the generated Go does not compile,
// the error names the TypeScript locations it came from.
func goBuild(ctx context.Context, cfg config.Config, wrapperDir, srcDir, output string) error {
	cmd := exec.CommandContext(ctx, "go", goBuildArgs(output)...)
	cmd.Dir = wrapperDir
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	mapped := mapGoBuildErrors(string(out), wrapperDir, srcDir, entryDisplayDir(cfg))
	if len(mapped.Problems) == 0 {
		return fmt.Errorf("go build failed: %w\n%s", err, string(out))
	}
	return mapped
}

func entryDisplayDir(cfg config.Config) string {
	entry := cfg.Abs(cfg.Entry)
	if info, err := os.Stat(entry); err == nil && !info.IsDir() {
		return filepath.Dir(entry)
	}
	return entry
}

func goBuildArgs(output string) []string {
	return []string{"build", "-mod=mod", "-buildvcs=false", "-o", output, "."}
}

func buildOutputPath(cfg config.Config, output string) string {
	if output == "" {
		return filepath.Join(cfg.Abs(cfg.Build.DistDir), "app")
	}
	if filepath.IsAbs(output) {
		return output
	}
	return cfg.Abs(output)
}

// Check runs the whole pipeline without producing a binary: godec validation,
// code generation and a type-checking go build of the generated module. A
// passing check means build will succeed.
func Check(ctx context.Context, cfg config.Config, compilerPath string) error {
	resolved, err := compiler.Resolve(compiler.ResolveOptions{Explicit: compilerPath, RootDir: cfg.RootDir})
	if err != nil {
		return err
	}
	workDir, srcDir, wrapperDir, err := prepare(ctx, cfg, resolved, "check-"+buildID(cfg), nil)
	if err != nil {
		return err
	}
	defer os.RemoveAll(workDir)
	return goBuild(ctx, cfg, wrapperDir, srcDir, os.DevNull)
}

const (
	runtimeModule  = "github.com/Gode-Ts/gode-runtime"
	runtimeVersion = "v0.1.2"
	gopressModule  = "github.com/Gode-Ts/gopress"
	gopressVersion = "v0.1.17"
	gonextModule   = "github.com/Gode-Ts/gonext"
	gonextVersion  = "v0.1.1-0.20261213072130-780bad1364ba"
)

func GenerateWorkerGoMod(wrapperDir string, rootDir string, framework string) string {
	var b strings.Builder
	b.WriteString("module gode.app/worker\n\n")
	b.WriteString("go 1.23.0\n\n")
	b.WriteString("require (\n")
	if framework == "gonext" {
		fmt.Fprintf(&b, "\t%s %s\n", gonextModule, gonextVersion)
		b.WriteString("\tgolang.org/x/sync v0.15.0\n")
		b.WriteString(")\n")
		if local, ok := localModulePath(rootDir, wrapperDir, "gonext"); ok {
			fmt.Fprintf(&b, "\nreplace %s => %s\n", gonextModule, filepath.ToSlash(local))
		}
		return b.String()
	}
	if framework == "gopress" {
		b.WriteString("\t")
		b.WriteString(gopressModule)
		b.WriteString(" ")
		b.WriteString(gopressVersion)
		b.WriteString("\n")
	} else {
		b.WriteString("\t")
		b.WriteString(runtimeModule)
		b.WriteString(" ")
		b.WriteString(runtimeVersion)
		b.WriteString("\n")
	}
	b.WriteString("\tgolang.org/x/sync v0.15.0\n")
	b.WriteString(")\n")
	if framework == "gopress" {
		if local, ok := localModulePath(rootDir, wrapperDir, "gopress"); ok {
			b.WriteString("\n")
			b.WriteString("replace ")
			b.WriteString(gopressModule)
			b.WriteString(" => ")
			b.WriteString(filepath.ToSlash(local))
			b.WriteString("\n")
		}
		return b.String()
	}
	if local, ok := localModulePath(rootDir, wrapperDir, "gode-runtime"); ok {
		b.WriteString("\n")
		b.WriteString("replace ")
		b.WriteString(runtimeModule)
		b.WriteString(" => ")
		b.WriteString(filepath.ToSlash(local))
		b.WriteString("\n")
	}
	return b.String()
}

// AddNPMRequires adds the Go modules listed in godec's gode_npm.json to a
// worker go.mod.
func AddNPMRequires(gomod string, manifest []byte) (string, error) {
	var m struct {
		Require map[string]string `json:"require"`
	}
	if err := json.Unmarshal(manifest, &m); err != nil {
		return "", fmt.Errorf("reading gode_npm.json: %w", err)
	}
	if len(m.Require) == 0 {
		return gomod, nil
	}
	paths := make([]string, 0, len(m.Require))
	for p := range m.Require {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var b strings.Builder
	b.WriteString(gomod)
	b.WriteString("\nrequire (\n")
	for _, p := range paths {
		fmt.Fprintf(&b, "\t%s %s\n", p, m.Require[p])
	}
	b.WriteString(")\n")
	return b.String(), nil
}

func localModulePath(rootDir string, wrapperDir string, moduleDir string) (string, bool) {
	candidates := moduleCandidates(rootDir, moduleDir)
	seen := map[string]bool{}
	for _, candidate := range candidates {
		abs, err := filepath.Abs(candidate)
		if err != nil || seen[abs] {
			continue
		}
		seen[abs] = true
		if _, err := os.Stat(filepath.Join(abs, "go.mod")); err != nil {
			continue
		}
		rel, err := filepath.Rel(wrapperDir, abs)
		if err != nil {
			return abs, true
		}
		if rel == "" {
			rel = "."
		}
		return rel, true
	}
	return "", false
}

func moduleCandidates(rootDir string, moduleDir string) []string {
	var bases []string
	addBase := func(path string) {
		if path == "" {
			return
		}
		bases = append(bases, path)
	}
	addBase(rootDir)
	if wd, err := os.Getwd(); err == nil {
		addBase(wd)
		addBase(filepath.Dir(wd))
	}
	addBase(".")
	addBase("..")

	var out []string
	for _, base := range bases {
		out = append(out,
			filepath.Join(base, moduleDir),
			filepath.Join(base, "..", moduleDir),
		)
	}
	// An app inside the module's own repository, as gonext/examples/app:
	// the ancestor of the project named after the module.
	if abs, err := filepath.Abs(rootDir); err == nil && rootDir != "" {
		for dir := abs; filepath.Dir(dir) != dir; dir = filepath.Dir(dir) {
			if filepath.Base(dir) == moduleDir {
				out = append(out, dir)
			}
		}
	}
	return out
}

func runCommand(ctx context.Context, resolved compiler.Command, args ...string) error {
	cmd := exec.CommandContext(ctx, resolved.Command, resolved.ArgsFor(args...)...)
	cmd.Dir = resolved.Dir
	cmd.Env = append(os.Environ(), "PATH=/opt/homebrew/Cellar/go/1.24.4/libexec/bin:"+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return &commandError{msg: fmt.Sprintf("%s %s failed: %v\n%s", resolved.Command, strings.Join(resolved.ArgsFor(args...), " "), err, string(out)), out: out}
	}
	return nil
}

// commandError is a godec run that failed, with what it wrote.
type commandError struct {
	msg string
	out []byte
}

func (e *commandError) Error() string { return e.msg }

// Diagnostics are the errors godec check found, one a line as
// file:line:column CODE severity: message, the files of the work copy
// named as the app's.
type Diagnostics struct {
	Lines []string
}

func (d *Diagnostics) Error() string {
	return "godec found problems in the TypeScript:\n" + strings.Join(d.Lines, "\n")
}

// asDiagnostics reads the JSON godec check wrote on err.
func asDiagnostics(err error, srcDir, displayDir string) (*Diagnostics, bool) {
	ce, ok := err.(*commandError)
	if !ok {
		return nil, false
	}
	start := bytes.IndexByte(ce.out, '[')
	if start < 0 {
		return nil, false
	}
	var list []struct {
		Code     string `json:"code"`
		Severity string `json:"severity"`
		Message  string `json:"message"`
		File     string `json:"file"`
		Start    struct {
			Line   int `json:"line"`
			Column int `json:"column"`
		} `json:"start"`
	}
	if json.Unmarshal(ce.out[start:], &list) != nil || len(list) == 0 {
		return nil, false
	}
	d := &Diagnostics{}
	for _, item := range list {
		file := item.File
		if rel, err := filepath.Rel(srcDir, file); err == nil && !strings.HasPrefix(rel, "..") {
			file = filepath.Join(displayDir, rel)
		}
		d.Lines = append(d.Lines, fmt.Sprintf("%s:%d:%d %s %s: %s", file, item.Start.Line, item.Start.Column, item.Code, item.Severity, item.Message))
	}
	return d, true
}

func buildID(cfg config.Config) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%d", cfg.Path, cfg.Server.Port, time.Now().UnixNano())))
	return hex.EncodeToString(sum[:])[:12]
}

func copyDir(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		if err := os.MkdirAll(dst, 0o755); err != nil {
			return err
		}
		return copyFile(src, filepath.Join(dst, filepath.Base(src)))
	}
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			name := d.Name()
			if name == "node_modules" || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return os.MkdirAll(target, 0o755)
		}
		switch filepath.Ext(path) {
		case ".ts", ".tsx", ".css":
			// TypeScript, JSX, and the stylesheets a Next.js app imports.
			return copyFile(path, target)
		}
		return nil
	})
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
