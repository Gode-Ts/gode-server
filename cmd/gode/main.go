package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/Gode-Ts/gode-server/internal/builder"
	"github.com/Gode-Ts/gode-server/internal/config"
	"github.com/Gode-Ts/gode-server/internal/supervisor"
)

const version = "0.1.20"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: gode <init|check|build|dev|serve|workspace|version>")
		return 2
	}
	switch args[0] {
	case "workspace":
		return runWorkspace(args[1:], stdout, stderr)
	case "version":
		fmt.Fprintf(stdout, "gode %s\n", version)
		return 0
	case "init":
		return runInit(args[1:], stdout, stderr)
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "build":
		return runBuild(args[1:], stdout, stderr)
	case "dev":
		return runDev(args[1:], stdout, stderr)
	case "serve":
		return runServe(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n", args[0])
		return 2
	}
}

func runInit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gode init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	framework := fs.String("framework", "gode", "project framework: gode, gopress or gonext")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	manifest := starterManifest
	sources := map[string]string{"app.ts": starterApp}
	switch *framework {
	case "", "gode":
	case "gopress":
		manifest = gopressStarterManifest
		sources = map[string]string{"app.ts": gopressStarterApp}
	case "gonext":
		manifest = strings.Replace(gopressStarterManifest, `"gopress"`, `"gonext"`, 1)
		sources = map[string]string{
			filepath.Join("app", "layout.tsx"):               gonextStarterLayout,
			filepath.Join("app", "page.tsx"):                 gonextStarterPage,
			filepath.Join("app", "api", "hello", "route.ts"): gonextStarterAPI,
		}
	default:
		fmt.Fprintf(stderr, "init failed: unsupported framework %q\n", *framework)
		return 2
	}
	files := map[string]string{filepath.Join(*dir, "gode.json"): manifest}
	for name, content := range sources {
		files[filepath.Join(*dir, "src", name)] = strings.ReplaceAll(content, "´", "`")
	}
	for path, content := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			fmt.Fprintf(stderr, "init failed: %v\n", err)
			return 1
		}
		if _, err := os.Stat(path); err == nil {
			continue
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			fmt.Fprintf(stderr, "init failed: %v\n", err)
			return 1
		}
	}
	fmt.Fprintf(stdout, "created Gode project in %s\n", *dir)
	return 0
}

func runCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gode check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", "gode.json", "config path")
	compilerPath := fs.String("compiler", "", "godec path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintf(stderr, "config error: %v\n", err)
		return 1
	}
	if err := builder.Check(context.Background(), cfg, *compilerPath); err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, "gode check passed")
	return 0
}

func runBuild(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gode build", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", "gode.json", "config path")
	output := fs.String("output", "", "output binary")
	compilerPath := fs.String("compiler", "", "godec path")
	host := fs.String("host", "", "server host")
	port := fs.Int("port", 0, "server port")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	result, err := builder.Build(context.Background(), builder.Options{ConfigPath: *cfgPath, Output: *output, Compiler: *compilerPath, Host: *host, Port: *port})
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "built %s\n", result.BinaryPath)
	return 0
}

func runDev(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gode dev", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", "gode.json", "config path")
	compilerPath := fs.String("compiler", "", "godec path")
	host := fs.String("host", "", "server host")
	port := fs.Int("port", 0, "server port")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	explicit := false
	fs.Visit(func(f *flag.Flag) { explicit = explicit || f.Name == "config" })
	if _, err := os.Stat(*cfgPath); err != nil && !explicit {
		// At the root of a monorepo: every app with a gode.json.
		cwd, _ := os.Getwd()
		if root := supervisor.WorkspaceRoot(cwd); root == cwd {
			apps := supervisor.WorkspaceApps(root)
			if len(apps) == 0 {
				fmt.Fprintf(stderr, "no gode.json in %s or in its workspace packages\n", root)
				return 1
			}
			if *port != 0 && len(apps) > 1 {
				fmt.Fprintln(stderr, "--port names one app's port: set each app's in its gode.json")
				return 2
			}
			return devApps(ctx, root, apps, *compilerPath, *host, *port, stdout, stderr)
		}
	}
	if err := supervisor.RunDev(ctx, supervisor.Options{ConfigPath: *cfgPath, Compiler: *compilerPath, Host: *host, Port: *port, Stdout: stdout, Stderr: stderr}); err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return 1
	}
	return 0
}

// devApps runs gode dev for each app of a workspace at once, their output
// prefixed with the app's directory, until ctx ends or one fails.
func devApps(ctx context.Context, root string, apps []string, compilerPath, host string, port int, stdout, stderr io.Writer) int {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type outcome struct {
		app string
		err error
	}
	done := make(chan outcome, len(apps))
	var mu sync.Mutex
	for _, app := range apps {
		name, _ := filepath.Rel(root, filepath.Dir(app))
		name = filepath.ToSlash(name)
		fmt.Fprintf(stdout, "gode dev: %s\n", name)
		out := &prefixWriter{mu: &mu, w: stdout, prefix: "[" + name + "] "}
		errOut := &prefixWriter{mu: &mu, w: stderr, prefix: "[" + name + "] "}
		go func(app, name string) {
			err := supervisor.RunDev(ctx, supervisor.Options{ConfigPath: app, Compiler: compilerPath, Host: host, Port: port, Stdout: out, Stderr: errOut})
			done <- outcome{name, err}
		}(app, name)
	}
	code := 0
	for range apps {
		o := <-done
		if o.err != nil && ctx.Err() == nil {
			fmt.Fprintf(stderr, "[%s] %v\n", o.app, o.err)
			code = 1
			cancel()
		}
	}
	return code
}

// prefixWriter writes each line with a prefix, whole lines at a time, so
// apps writing at once do not mix their lines.
type prefixWriter struct {
	mu     *sync.Mutex
	w      io.Writer
	prefix string
	buf    []byte
}

func (p *prefixWriter) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.buf = append(p.buf, b...)
	for {
		i := bytes.IndexByte(p.buf, '\n')
		if i < 0 {
			break
		}
		if _, err := fmt.Fprintf(p.w, "%s%s\n", p.prefix, p.buf[:i]); err != nil {
			return len(b), err
		}
		p.buf = p.buf[i+1:]
	}
	return len(b), nil
}

func runServe(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gode serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	bin := fs.String("bin", "", "binary to run")
	host := fs.String("host", "", "server host")
	port := fs.Int("port", 0, "server port")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *bin == "" {
		fmt.Fprintln(stderr, "missing --bin")
		return 2
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := exec.CommandContext(ctx, *bin)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	env := os.Environ()
	if *host != "" {
		env = append(env, "GODE_HOST="+*host)
	}
	if *port != 0 {
		env = append(env, "GODE_PORT="+strconv.Itoa(*port))
	}
	cmd.Env = env
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return 1
	}
	return 0
}

const starterManifest = `{
  "entry": "./src",
  "out": "./.gode/gen",
  "package": "app",
  "server": {
    "host": "127.0.0.1",
    "port": 3000,
    "middlewares": ["requestLogger"],
    "context": {
      "headers": ["authorization"],
      "query": ["page"],
      "cookies": ["session"]
    },
    "resources": {
      "users": {
        "prefix": "/users",
        "middlewares": ["requireAuth"],
        "routes": [
          {
            "method": "GET",
            "path": "/:id",
            "handler": "getUser",
            "middlewares": ["auditUserRead"]
          }
        ]
      }
    }
  },
  "build": {
    "workDir": "./.gode/work",
    "binDir": "./.gode/bin",
    "distDir": "./dist",
    "reloadDebounce": "250ms",
    "startupTimeout": "5s",
    "shutdownTimeout": "10s"
  }
}
`

const starterApp = `export async function requestLogger(ctx: GodeContext): Promise<GodeMiddlewareResult> {
  return { continue: true, ctx }
}

export async function requireAuth(ctx: GodeContext): Promise<GodeMiddlewareResult> {
  if (ctx.headerAuthorization == "") {
    return { continue: false, ctx, status: 401, body: "unauthorized", contentType: "text/plain" }
  }

  return { continue: true, ctx }
}

export async function auditUserRead(ctx: GodeContext): Promise<GodeMiddlewareResult> {
  return { continue: true, ctx }
}

export async function getUser(ctx: GodeContext): Promise<GodeResponse> {
  return { status: 200, body: ctx.paramId, contentType: "text/plain" }
}
`

const gopressStarterManifest = `{
  "framework": "gopress",
  "entry": "./src",
  "out": "./.gode/gen",
  "package": "app",
  "server": {
    "host": "127.0.0.1",
    "port": 3000
  },
  "build": {
    "workDir": "./.gode/work",
    "binDir": "./.gode/bin",
    "distDir": "./dist",
    "reloadDebounce": "250ms",
    "startupTimeout": "5s",
    "shutdownTimeout": "10s"
  }
}
`

const gopressStarterApp = `import gopress, { Request, Response } from "gopress"

const app = gopress()

app.use(gopress.json())

app.get("/users/:id", async (req: Request, res: Response) => {
  res.status(200).send(req.params.id)
})

export default app
`

// The gonext starters: a Next.js App Router app, as create-next-app
// makes one, which gode compiles to Go.
const gonextStarterLayout = `import type { Metadata } from "next"

export const metadata: Metadata = {
  title: "gonext",
  description: "Next.js, compiled to Go",
}

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  )
}
`

const gonextStarterPage = `type Props = { searchParams: Promise<{ name?: string }> }

export default async function Home({ searchParams }: Props) {
  const { name } = await searchParams
  return (
    <main>
      <h1>Hello, {name ?? "world"}!</h1>
      <p>Edit src/app/page.tsx.</p>
    </main>
  )
}
`

const gonextStarterAPI = `import { NextResponse } from "next/server"

// GET /api/hello
export async function GET() {
  return NextResponse.json({ message: "hello from gonext" })
}
`
