package supervisor

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Gode-Ts/gode-server/internal/config"
)

// workspace writes a pnpm workspace: apps/web depends on packages/domain,
// which depends on packages/contracts; apps/web also links a package from
// outside the workspace and has an npm package in node_modules.
func workspace(t *testing.T) string {
	root, _ := workspaceAndOutside(t)
	return root
}

// workspaceAndOutside is workspace, and the directory of the package it
// links from outside.
func workspaceAndOutside(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	write := func(name, content string) {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := func(target, name string) {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.Symlink(target, p); err != nil {
			t.Fatal(err)
		}
	}
	write("pnpm-workspace.yaml", "packages:\n  - apps/*\n  - packages/*\n")
	write("apps/web/package.json", `{"name":"web","dependencies":{"@w/domain":"workspace:*","outside":"link:../../../outside","left-pad":"1.0.0"}}`)
	write("apps/web/gode.json", `{"framework":"gonext","entry":"./src"}`)
	write("apps/web/src/app/page.tsx", "export default function Page() { return <p>hi</p> }\n")
	write("apps/api/package.json", `{"name":"api"}`)
	write("apps/api/gode.json", `{"framework":"gopress","entry":"./src/app.ts"}`)
	write("apps/api/node_modules/x/gode.json", `{}`)
	write("packages/domain/package.json", `{"name":"@w/domain","dependencies":{"@w/contracts":"workspace:*"}}`)
	write("packages/domain/src/index.ts", "export const x = 1\n")
	write("packages/contracts/package.json", `{"name":"@w/contracts"}`)
	write("packages/contracts/src/index.ts", "export const y = 1\n")
	write("apps/web/node_modules/left-pad/package.json", `{"name":"left-pad"}`)
	link("../../../../packages/domain", "apps/web/node_modules/@w/domain")
	link("../../../contracts", "packages/domain/node_modules/@w/contracts")
	outside := t.TempDir()
	if r, err := filepath.EvalSymlinks(outside); err == nil {
		outside = r
	}
	os.WriteFile(filepath.Join(outside, "package.json"), []byte(`{"name":"outside"}`), 0o644)
	link(outside, "apps/web/node_modules/outside")
	return root, outside
}

func TestWorkspacePackages(t *testing.T) {
	root, outside := workspaceAndOutside(t)
	if got := WorkspaceRoot(filepath.Join(root, "apps", "web", "src")); got != root {
		t.Fatalf("root = %q, want %q", got, root)
	}
	// The package linked from another checkout is compiled with the app
	// too, so it is watched; left-pad, in node_modules, is not.
	got := WorkspacePackages(filepath.Join(root, "apps", "web"))
	want := []string{filepath.Join(root, "packages", "domain"), filepath.Join(root, "packages", "contracts"), outside}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("packages = %q, want %q", got, want)
	}
	if got := WorkspacePackages(filepath.Join(root, "apps", "api")); len(got) != 0 {
		t.Fatalf("api has no workspace packages, got %q", got)
	}
	if got := WorkspacePackages(t.TempDir()); got != nil {
		t.Fatalf("outside a workspace, got %q", got)
	}
	// An app of no workspace that links a package of another checkout.
	app := t.TempDir()
	os.WriteFile(filepath.Join(app, "package.json"), []byte(`{"name":"app","dependencies":{"outside":"link:x"}}`), 0o644)
	os.MkdirAll(filepath.Join(app, "node_modules"), 0o755)
	os.Symlink(outside, filepath.Join(app, "node_modules", "outside"))
	if got := WorkspacePackages(app); !reflect.DeepEqual(got, []string{outside}) {
		t.Fatalf("app of no workspace: packages = %q, want %q", got, []string{outside})
	}
}

func TestWorkspaceApps(t *testing.T) {
	root := workspace(t)
	got := WorkspaceApps(root)
	want := []string{filepath.Join(root, "apps", "api", "gode.json"), filepath.Join(root, "apps", "web", "gode.json")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("apps = %q, want %q", got, want)
	}
}

// A change to a workspace package the app imports is a change to the app.
func TestLatestModTimeSeesWorkspacePackages(t *testing.T) {
	root := workspace(t)
	cfg, err := config.Load(filepath.Join(root, "apps", "web", "gode.json"))
	if err != nil {
		t.Fatal(err)
	}
	before := latestModTime(cfg)
	later := before.Add(2 * time.Second)
	contracts := filepath.Join(root, "packages", "contracts", "src", "index.ts")
	if err := os.Chtimes(contracts, later, later); err != nil {
		t.Fatal(err)
	}
	if got := latestModTime(cfg); !got.Equal(later) {
		t.Fatalf("latest = %v, want the contracts change %v", got, later)
	}
	ignored := filepath.Join(root, "apps", "web", "node_modules", "left-pad", "package.json")
	evenLater := later.Add(2 * time.Second)
	os.Chtimes(ignored, evenLater, evenLater)
	if got := latestModTime(cfg); !got.Equal(later) {
		t.Fatalf("an npm package's change counted: %v", got)
	}
}
