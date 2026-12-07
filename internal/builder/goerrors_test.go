package builder

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMapGoBuildErrorsPointsAtTypeScript(t *testing.T) {
	wrapperDir := t.TempDir()
	srcDir := t.TempDir()
	goSrc := "package main\n\nfunc Handler() string {\n\treturn greeting.toUpperCase()\n}\n\nvar _ = Auth\n"
	if err := os.WriteFile(filepath.Join(wrapperDir, generatedFile), []byte(goSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	tsSrc := "import gopress from \"gopress\"\nfunction auth() {}\nconst greeting = \"hola\"\nres.send(greeting.toUpperCase())\n"
	if err := os.WriteFile(filepath.Join(srcDir, "app.ts"), []byte(tsSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "gode_prelude.ts"), []byte("declare type greeting = {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	output := "# gode.app/worker\n" +
		"./gode_gen.go:4:18: greeting.toUpperCase undefined (type string has no field or method toUpperCase)\n" +
		"./gode_gen.go:7:9: undefined: Auth\n" +
		"./main.go:3:2: something else\n"

	err := mapGoBuildErrors(output, wrapperDir, srcDir, "/proj/src")
	if len(err.Problems) != 3 {
		t.Fatalf("expected 3 problems, got %d: %+v", len(err.Problems), err.Problems)
	}
	first := err.Problems[0]
	if first.TSFile != "/proj/src/app.ts" || first.TSLine != 4 || first.TSCol != 19 || first.Snippet != "greeting.toUpperCase" {
		t.Fatalf("unexpected mapping for method call: %+v", first)
	}
	second := err.Problems[1]
	if second.TSFile != "/proj/src/app.ts" || second.TSLine != 2 || second.Snippet != "auth" {
		t.Fatalf("exported Go name should map back to the TypeScript name: %+v", second)
	}
	if third := err.Problems[2]; third.TSFile != "" || third.GoFile != "main.go" {
		t.Fatalf("errors outside generated code must not be mapped: %+v", third)
	}
	msg := err.Error()
	for _, want := range []string{
		"/proj/src/app.ts:4:19 GODE_CODEGEN_002 error: greeting.toUpperCase undefined",
		"generated Go: return greeting.toUpperCase()",
		"main.go:3 GODE_CODEGEN_002 error: something else",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("error message missing %q:\n%s", want, msg)
		}
	}
}
