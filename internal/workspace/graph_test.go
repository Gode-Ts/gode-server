package workspace

import (
	"reflect"
	"strings"
	"testing"
)

func example() Manifest {
	return Manifest{[]Package{
		{Name: "ui", Dir: "apps/ui", DependsOn: []string{"domain", "contracts"}},
		{Name: "contracts", Dir: "packages/contracts"},
		{Name: "api", Dir: "apps/api", DependsOn: []string{"domain"}},
		{Name: "domain", Dir: "packages/domain", DependsOn: []string{"contracts"}},
	}}
}

func TestPlan(t *testing.T) {
	for _, tc := range []struct{ changes, want []string }{
		{nil, []string{"contracts", "domain", "api", "ui"}},
		{[]string{"ui"}, []string{"ui"}},
		{[]string{"contracts"}, []string{"contracts", "domain", "api", "ui"}},
		{[]string{"domain", "ui"}, []string{"domain", "api", "ui"}},
	} {
		got, err := example().Plan(tc.changes)
		if err != nil {
			t.Fatal(err)
		}
		names := make([]string, 0, len(got))
		for _, p := range got {
			names = append(names, p.Name)
		}
		if !reflect.DeepEqual(names, tc.want) {
			t.Errorf("changed=%v got %v, want %v", tc.changes, names, tc.want)
		}
	}
}

func TestInvalidGraphBeforePartialBuild(t *testing.T) {
	for _, tc := range []struct {
		label, diagnostic string
		edit              func(*Manifest)
	}{
		{"cycle", "cycle", func(m *Manifest) { m.Packages[1].DependsOn = []string{"domain"} }},
		{"dangling", "missing dependency", func(m *Manifest) { m.Packages[3].DependsOn = []string{"absent"} }},
		{"duplicate name", "duplicate", func(m *Manifest) { m.Packages[0].Name = "api" }},
		{"duplicate directory", "share dir", func(m *Manifest) { m.Packages[0].Dir = "apps/api/." }},
		{"outside", "workspace-local", func(m *Manifest) { m.Packages[0].Dir = "../other" }},
	} {
		t.Run(tc.label, func(t *testing.T) {
			m := example()
			tc.edit(&m)
			if _, err := m.Plan([]string{"api"}); err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
				t.Fatalf("got %v", err)
			}
		})
	}
	if _, err := example().Plan([]string{"missing"}); err == nil {
		t.Fatal("nonexistent changed target accepted")
	}
}

func TestChangesByPath(t *testing.T) {
	m := example()
	for _, tc := range []struct {
		file string
		want []string
	}{
		{"apps/ui/src/deleted.tsx", []string{"ui"}},
		{"packages/contracts/package.json", []string{"contracts"}},
		{"pnpm-lock.yaml", nil},
		{"go.work", nil},
		{"apps/uix/index.ts", nil},
	} {
		got, err := m.ChangedPackages([]string{tc.file}, nil)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%s: %v, %v", tc.file, got, err)
		}
	}
	if _, err := m.ChangedPackages([]string{"../other"}, nil); err == nil {
		t.Fatal("accepted external path")
	}
}
