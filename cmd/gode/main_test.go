package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestRunVersion(t *testing.T) {
	var stdout, stderr strings.Builder
	code := run([]string{"version"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected 0, got %d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "gode ") {
		t.Fatalf("unexpected version output %q", stdout.String())
	}
}

func TestRunInitCreatesStarterProject(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr strings.Builder
	code := run([]string{"init", "--dir", dir}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected 0, got %d stderr=%s", code, stderr.String())
	}
	for _, path := range []string{"gode.json", filepath.Join("src", "app.ts")} {
		if _, err := os.Stat(filepath.Join(dir, path)); err != nil {
			t.Fatalf("expected %s: %v", path, err)
		}
	}
}

func TestRunInitCreatesGopressStarterProject(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr strings.Builder
	code := run([]string{"init", "--framework", "gopress", "--dir", dir}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected 0, got %d stderr=%s", code, stderr.String())
	}
	manifest, err := os.ReadFile(filepath.Join(dir, "gode.json"))
	if err != nil {
		t.Fatal(err)
	}
	app, err := os.ReadFile(filepath.Join(dir, "src", "app.ts"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"framework": "gopress"`, `"entry": "./src"`} {
		if !strings.Contains(string(manifest), want) {
			t.Fatalf("gopress manifest missing %q:\n%s", want, manifest)
		}
	}
	for _, want := range []string{`import gopress`, `app.get("/users/:id"`, `export default app`} {
		if !strings.Contains(string(app), want) {
			t.Fatalf("gopress starter app missing %q:\n%s", want, app)
		}
	}
}

func TestRunInitCreatesGonextStarterProject(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr strings.Builder
	if code := run([]string{"init", "--framework", "gonext", "--dir", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("expected 0, got %d stderr=%s", code, stderr.String())
	}
	read := func(path string) string {
		b, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if m := read("gode.json"); !strings.Contains(m, `"framework": "gonext"`) {
		t.Fatalf("manifest:\n%s", m)
	}
	for path, want := range map[string]string{
		"src/app/layout.tsx":         "export default function RootLayout({ children }",
		"src/app/page.tsx":           "export default async function Home({ searchParams }: Props)",
		"src/app/api/hello/route.ts": "export async function GET()",
	} {
		if got := read(path); !strings.Contains(got, want) {
			t.Fatalf("%s missing %q:\n%s", path, want, got)
		}
	}
}

func TestPrefixWriterWritesWholeLines(t *testing.T) {
	var out strings.Builder
	var mu sync.Mutex
	w := &prefixWriter{mu: &mu, w: &out, prefix: "[apps/web] "}
	w.Write([]byte("gode dev serv"))
	w.Write([]byte("ing 127.0.0.1:8080\nbuilt\n"))
	if got, want := out.String(), "[apps/web] gode dev serving 127.0.0.1:8080\n[apps/web] built\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestDevAtWorkspaceRootWithoutApps(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "pnpm-workspace.yaml"), []byte("packages: []\n"), 0o644)
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	os.Chdir(root)
	var stdout, stderr strings.Builder
	if code := run([]string{"dev"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "no gode.json") {
		t.Fatalf("code %d, stderr %q", code, stderr.String())
	}
}
