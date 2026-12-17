package builder

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestAsDiagnosticsNamesTheAppsFiles(t *testing.T) {
	src := filepath.Join("/w", "apps", "api", ".gode", "work", "abc", "src")
	out := `[{"code":"GODE_TYPE_002","severity":"error","message":"expected string, got number","file":"` + filepath.Join(src, "app.ts") + `","start":{"line":3,"column":7}},
{"code":"GODE_TYPE_002","severity":"error","message":"bad","file":"/w/packages/domain/src/index.ts","start":{"line":9,"column":1}}]`
	d, ok := asDiagnostics(&commandError{msg: "failed", out: []byte(out)}, src, "/w/apps/api/src")
	if !ok {
		t.Fatal("not read as diagnostics")
	}
	want := "/w/apps/api/src/app.ts:3:7 GODE_TYPE_002 error: expected string, got number\n/w/packages/domain/src/index.ts:9:1 GODE_TYPE_002 error: bad"
	if got := strings.Join(d.Lines, "\n"); got != filepath.FromSlash(want) {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if _, ok := asDiagnostics(&commandError{msg: "x", out: []byte("panic: boom")}, src, "/w"); ok {
		t.Fatal("a crash is not diagnostics")
	}
}
