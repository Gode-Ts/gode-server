// Package gonext turns a gonext project into a gopress app: routes come
// from files, as in Next.js.
//
//	src/pages/index.ts        GET /            export default function Home(req: Request): string
//	src/pages/tasks/[id].ts   GET /tasks/:id   (req.params.id)
//	src/pages/_layout.ts      wraps each page: export default function Layout(body: string, req: Request): string
//	src/api/tasks.ts          /api/tasks       export function GET / POST / PUT / PATCH / DELETE (req, res)
//	src/api/tasks/[id].ts     /api/tasks/:id
//
// A page returns its HTML, or a Promise of it when it is async. Every other
// file under src is shared code. Generate renames the exports of pages and
// API files, which share one namespace once compiled, and writes the app
// that registers them.
package gonext

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// RoutesFile is the file Generate writes into the sources.
const RoutesFile = "gode_gonext_routes.ts"

var (
	defaultFunc = regexp.MustCompile(`export\s+default\s+(async\s+)?function(\s+[A-Za-z_$][\w$]*)?\s*\(`)
	methodFunc  = regexp.MustCompile(`export\s+(async\s+)?function\s+(GET|POST|PUT|PATCH|DELETE)\s*\(`)
	segment     = regexp.MustCompile(`^\[([A-Za-z_][\w]*)\]$`)
)

// Route is one route Generate registered.
type Route struct {
	Method, Path, File string
}

type page struct {
	route, fn, file string
	async           bool
}

// Generate rewrites the pages and API files under srcDir and writes the
// app, returning its routes.
func Generate(srcDir string) ([]Route, error) {
	var routes []Route
	var pages []page
	layout, layoutAsync := "", false
	pagesDir := filepath.Join(srcDir, "pages")
	err := walk(pagesDir, func(path, rel string) error {
		if rel != "_layout.ts" && strings.HasPrefix(filepath.Base(rel), "_") {
			return nil // a file of the pages, not a page
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		m := defaultFunc.FindSubmatchIndex(src)
		if m == nil {
			return fmt.Errorf("%s: a page needs export default function Name(req: Request): string", path)
		}
		async := m[2] >= 0
		route, id, err := routeOf(rel)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		fn := "gonext_page_" + id
		if rel == "_layout.ts" {
			fn, layout, layoutAsync = "gonext_layout", "gonext_layout", async
		} else {
			pages = append(pages, page{route, fn, path, async})
		}
		head := "export function "
		if async {
			head = "export async function "
		}
		out := append([]byte{}, src[:m[0]]...)
		out = append(out, head+fn+"("...)
		out = append(out, src[m[1]:]...)
		return os.WriteFile(path, out, 0o644)
	})
	if err != nil {
		return nil, err
	}
	type handler struct{ method, route, fn, file string }
	var handlers []handler
	apiDir := filepath.Join(srcDir, "api")
	err = walk(apiDir, func(path, rel string) error {
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		route, id, err := routeOf(rel)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		route = "/api" + strings.TrimSuffix(route, "/")
		if route == "/api" {
			route = "/api/"
		}
		found := false
		out := methodFunc.ReplaceAllFunc(src, func(b []byte) []byte {
			sub := methodFunc.FindSubmatch(b)
			method := string(sub[2])
			fn := "gonext_api_" + id + "_" + method
			handlers = append(handlers, handler{strings.ToLower(method), route, fn, path})
			found = true
			return []byte("export " + string(sub[1]) + "function " + fn + "(")
		})
		if !found {
			return fmt.Errorf("%s: an API file exports functions named GET, POST, PUT, PATCH or DELETE", path)
		}
		return os.WriteFile(path, out, 0o644)
	})
	if err != nil {
		return nil, err
	}
	if len(pages) == 0 && len(handlers) == 0 {
		return nil, fmt.Errorf("gonext: no pages in %s and no API files in %s", pagesDir, apiDir)
	}
	// Static routes before dynamic ones, as Next.js matches them.
	sort.SliceStable(pages, func(i, j int) bool { return dynamic(pages[i].route) < dynamic(pages[j].route) })
	sort.SliceStable(handlers, func(i, j int) bool { return dynamic(handlers[i].route) < dynamic(handlers[j].route) })
	for _, h := range handlers {
		routes = append(routes, Route{strings.ToUpper(h.method), h.route, h.file})
	}
	for _, p := range pages {
		routes = append(routes, Route{"GET", p.route, p.file})
	}

	var b strings.Builder
	b.WriteString("// Written by gonext: the routes of src/pages and src/api.\n")
	b.WriteString("import gopress, { Request, Response } from \"gopress\"\n\n")
	b.WriteString("const app = gopress()\n\n")
	b.WriteString("app.use(gopress.json())\n\n")
	for _, h := range handlers {
		fmt.Fprintf(&b, "app.%s(%q, %s)\n", h.method, h.route, h.fn)
	}
	if len(handlers) > 0 {
		b.WriteString("\n")
	}
	for _, p := range pages {
		async := p.async || layoutAsync
		head := "(req: Request, res: Response) => {"
		if async {
			head = "async (req: Request, res: Response) => {"
		}
		body := call(p.fn, p.async, "req")
		if layout != "" {
			body = call(layout, layoutAsync, body+", req")
		}
		fmt.Fprintf(&b, "app.get(%q, %s\n  res.type(\"text/html; charset=utf-8\").send(%s)\n})\n\n", p.route, head, body)
	}
	b.WriteString("export default app\n")
	if err := os.WriteFile(filepath.Join(srcDir, RoutesFile), []byte(b.String()), 0o644); err != nil {
		return nil, err
	}
	return routes, nil
}

func call(fn string, async bool, args string) string {
	if async {
		return "await " + fn + "(" + args + ")"
	}
	return fn + "(" + args + ")"
}

func dynamic(route string) int {
	return strings.Count(route, ":")
}

// walk visits the .ts files under dir, if it exists, with their paths
// relative to it.
func walk(dir string, f func(path, rel string) error) error {
	if _, err := os.Stat(dir); err != nil {
		return nil
	}
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".ts") || strings.HasSuffix(path, ".d.ts") {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		return f(path, filepath.ToSlash(rel))
	})
}

// routeOf is the route of a file, relative to pages or api, and a name
// for it: tasks/[id].ts is /tasks/:id, tasks_id; index.ts is /.
func routeOf(rel string) (route, id string, err error) {
	parts := strings.Split(strings.TrimSuffix(rel, ".ts"), "/")
	if parts[len(parts)-1] == "index" {
		parts = parts[:len(parts)-1]
	}
	var segs, ids []string
	for _, p := range parts {
		if m := segment.FindStringSubmatch(p); m != nil {
			segs = append(segs, ":"+m[1])
			ids = append(ids, m[1])
			continue
		}
		if strings.ContainsAny(p, "[]") {
			return "", "", fmt.Errorf("a dynamic segment is written [name], got %q", p)
		}
		segs = append(segs, p)
		ids = append(ids, regexp.MustCompile(`\W`).ReplaceAllString(p, "_"))
	}
	if len(ids) == 0 {
		ids = []string{"index"}
	}
	return "/" + strings.Join(segs, "/"), strings.Join(ids, "_"), nil
}
