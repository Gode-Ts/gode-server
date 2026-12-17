package builder

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStageWorkspaceSources(t *testing.T) {
	root := t.TempDir()
	write := func(name, value string) string {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	app := write("app/entry.ts", "export const app = true")
	lib := write("shared/index.ts", "export function label(): string { return \"ok\" }")
	deps := []SourceDependency{{Name: "@inbox/domain", Entry: filepath.Dir(lib)}}
	dest := filepath.Join(root, "out")
	if err := StageSources(app, dest, deps); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dest, "workspace", "@inbox", "domain", "index.ts"))
	if err != nil || !strings.Contains(string(b), "label") {
		t.Fatalf("missing mounted source: %q %v", b, err)
	}
	write("app/workspace/@inbox/domain/index.ts", "original")
	if err := StageSources(filepath.Dir(app), filepath.Join(root, "conflict"), deps); err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("collision: %v", err)
	}
	if err := StageSources(app, filepath.Join(root, "invalid"), []SourceDependency{{Name: "../other", Entry: lib}}); err == nil {
		t.Fatal("accepted invalid mount")
	}
}
