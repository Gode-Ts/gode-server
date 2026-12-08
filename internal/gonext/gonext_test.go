package gonext

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, src string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGenerateRoutesFromFiles(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "pages/index.ts", "export default function Home(req: Request): string { return \"home\" }\n")
	write(t, dir, "pages/tasks/[id].ts", "export default async function Task(req: Request): Promise<string> { return req.params.id }\n")
	write(t, dir, "pages/_layout.ts", "export default function Layout(body: string, req: Request): string { return body }\n")
	write(t, dir, "pages/_parts.ts", "export function part(): string { return \"\" }\n")
	write(t, dir, "api/tasks.ts", "export function GET(req: Request, res: Response): void {}\nexport async function POST(req: Request, res: Response): Promise<void> {}\n")
	write(t, dir, "api/tasks/[id].ts", "export function DELETE(req: Request, res: Response): void {}\n")
	write(t, dir, "lib/db.ts", "export function GET(): number { return 1 }\n")

	routes, err := Generate(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range routes {
		got = append(got, r.Method+" "+r.Path)
	}
	want := "GET /api/tasks,POST /api/tasks,DELETE /api/tasks/:id,GET /,GET /tasks/:id"
	if strings.Join(got, ",") != want {
		t.Fatalf("routes = %s, want %s", strings.Join(got, ","), want)
	}
	app, err := os.ReadFile(filepath.Join(dir, RoutesFile))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		`app.get("/api/tasks", gonext_api_tasks_GET)`,
		`app.post("/api/tasks", gonext_api_tasks_POST)`,
		`app.delete("/api/tasks/:id", gonext_api_tasks_id_DELETE)`,
		`send(gonext_layout(gonext_page_index(req), req))`,
		"async (req: Request, res: Response) => {\n  res.type(\"text/html; charset=utf-8\").send(gonext_layout(await gonext_page_tasks_id(req), req))",
		"export default app",
	} {
		if !strings.Contains(string(app), s) {
			t.Errorf("app is missing %q:\n%s", s, app)
		}
	}
	// The static page is registered before the dynamic one.
	if strings.Index(string(app), `app.get("/",`) > strings.Index(string(app), `app.get("/tasks/:id"`) {
		t.Errorf("static routes go first:\n%s", app)
	}
	for file, s := range map[string]string{
		"pages/index.ts":      "export function gonext_page_index(",
		"pages/tasks/[id].ts": "export async function gonext_page_tasks_id(",
		"api/tasks.ts":        "export async function gonext_api_tasks_POST(",
		"lib/db.ts":           "export function GET()",
		"pages/_parts.ts":     "export function part()",
	} {
		src, _ := os.ReadFile(filepath.Join(dir, file))
		if !strings.Contains(string(src), s) {
			t.Errorf("%s: want %q, got:\n%s", file, s, src)
		}
	}
}

func TestGenerateErrors(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"page without default": {"pages/index.ts": "export function Home(): string { return \"\" }\n"},
		"api without methods":  {"api/x.ts": "export function handler(): void {}\n"},
		"bad segment":          {"pages/[a-b].ts": "export default function P(): string { return \"\" }\n"},
		"nothing":              {"lib/x.ts": "export const a = 1\n"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for f, src := range files {
				write(t, dir, f, src)
			}
			if _, err := Generate(dir); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
