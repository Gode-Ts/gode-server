// Package diff_test runs each app in testdata/cases compiled to Go by gode,
// once per gopress compiler ("legacy", the original one, and "v2", the
// typed pipeline and default), and as TypeScript on Node against a reference implementation of
// the gopress API. The servers get the same requests and must answer the same
// status, content type and body. A case with "knownGap" (original compiler)
// or "knownGapV2" documents a construct that compiler does not handle yet: it
// must still differ (or fail to build), so the suite notices when a gap is
// fixed and the marker can be removed.
package diff_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

type diffCase struct {
	KnownGap   string        `json:"knownGap"`
	KnownGapV2 string        `json:"knownGapV2"`
	Requests   []diffRequest `json:"requests"`
}

var compilers = []string{"legacy", "v2"}

type diffRequest struct {
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
}

type observed struct {
	Status      int
	ContentType string
	Body        string
}

func TestGopressMatchesNode(t *testing.T) {
	if testing.Short() {
		t.Skip("differential tests build every case; skipped in -short mode")
	}
	node := requireNode(t)
	root := repoRoot(t)
	tools := t.TempDir()
	gode := filepath.Join(tools, "gode")
	goCmd(t, root, "build", "-o", gode, "./cmd/gode")

	casesDir := filepath.Join(root, "test", "diff", "testdata", "cases")
	entries, err := os.ReadDir(casesDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		for _, compiler := range compilers {
			t.Run(name+"/"+compiler, func(t *testing.T) {
				t.Parallel()
				spec := loadCase(t, filepath.Join(casesDir, name, "case.json"))
				gap, gapKey := spec.KnownGap, "knownGap"
				if compiler == "v2" {
					gap, gapKey = spec.KnownGapV2, "knownGapV2"
				}
				appSrc := filepath.Join(casesDir, name, "app.ts")
				mismatches, buildErr := runCase(t, root, gode, node, appSrc, compiler, spec)
				switch {
				case gap == "" && buildErr != nil:
					t.Fatalf("gode build failed:\n%v", buildErr)
				case gap == "" && len(mismatches) > 0:
					t.Fatalf("Go and Node disagree:\n%s", strings.Join(mismatches, "\n"))
				case gap != "" && buildErr == nil && len(mismatches) == 0:
					t.Fatalf("known gap %q is fixed: Go and Node now agree; remove %s from case.json", gap, gapKey)
				case gap != "":
					t.Logf("known gap: %s", gap)
				}
			})
		}
	}
}

func runCase(t *testing.T, root, gode, node, appSrc, compiler string, spec diffCase) ([]string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	bin, err := buildGoApp(ctx, t, root, gode, appSrc, compiler)
	if err != nil {
		return nil, err
	}
	goURL := startServer(ctx, t, exec.CommandContext(ctx, bin), "GODE_PORT")
	nodeURL := startServer(ctx, t, nodeAppCommand(ctx, t, root, node, appSrc), "PORT")

	var mismatches []string
	for _, req := range spec.Requests {
		goResp := doRequest(t, goURL, req)
		nodeResp := doRequest(t, nodeURL, req)
		if diff := compare(goResp, nodeResp, compiler == "v2"); diff != "" {
			mismatches = append(mismatches, fmt.Sprintf("%s %s: %s", req.Method, req.Path, diff))
		}
	}
	return mismatches, nil
}

func buildGoApp(ctx context.Context, t *testing.T, root, gode, appSrc, compiler string) (string, error) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	copyFile(t, appSrc, filepath.Join(dir, "src", "app.ts"))
	copyCaseExtras(t, filepath.Dir(appSrc), dir, true)
	manifest := `{"framework": "gopress", "compiler": "` + compiler + `", "entry": "./src", "out": "./.gode/gen", "package": "app",
  "server": {"host": "127.0.0.1", "port": 3000},
  "build": {"workDir": "./.gode/work", "binDir": "./.gode/bin", "distDir": "./dist"}}`
	if err := os.WriteFile(filepath.Join(dir, "gode.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "dist", "app")
	// Run from the repo root so gode resolves the sibling gode-compiler and
	// gopress checkouts, exactly like the e2e tests.
	cmd := exec.CommandContext(ctx, gode, "build", "--config", filepath.Join(dir, "gode.json"), "--output", bin)
	cmd.Dir = root
	cmd.Env = withoutEnv(os.Environ(), "GODEC")
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("%v\n%s", err, out)
	}
	return bin, nil
}

// nodeAppCommand lays out a tiny Node project: the case's app.ts, the gopress
// reference package and a runner that listens on $PORT.
func nodeAppCommand(ctx context.Context, t *testing.T, root, node, appSrc string) *exec.Cmd {
	dir := t.TempDir()
	copyFile(t, appSrc, filepath.Join(dir, "app.ts"))
	copyCaseExtras(t, filepath.Dir(appSrc), dir, false)
	pkgDir := filepath.Join(dir, "node_modules", "gopress")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	copyFile(t, filepath.Join(root, "test", "diff", "testdata", "gopress-node", "index.js"), filepath.Join(pkgDir, "index.js"))
	writeFile(t, filepath.Join(pkgDir, "package.json"), `{"name": "gopress", "type": "module", "main": "index.js"}`)
	writeFile(t, filepath.Join(dir, "package.json"), `{"type": "module"}`)
	writeFile(t, filepath.Join(dir, "runner.mjs"), `import app from "./app.ts"
await app.listen(Number(process.env.PORT))
`)
	cmd := exec.CommandContext(ctx, node, "--disable-warning=ExperimentalWarning", "runner.mjs")
	cmd.Dir = dir
	return cmd
}

func startServer(ctx context.Context, t *testing.T, cmd *exec.Cmd, portEnv string) string {
	t.Helper()
	port := freePort(t)
	cmd.Env = append(os.Environ(), fmt.Sprintf("%s=%d", portEnv, port))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var logs bytes.Buffer
	cmd.Stdout = &logs
	cmd.Stderr = &logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
	})
	url := fmt.Sprintf("http://127.0.0.1:%d", port)
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 100*time.Millisecond); err == nil {
			conn.Close()
			return url
		}
		if ctx.Err() != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("%s did not start listening:\n%s", cmd.Path, logs.String())
	return ""
}

var noRedirects = &http.Client{
	Timeout: 10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func doRequest(t *testing.T, base string, spec diffRequest) observed {
	t.Helper()
	req, err := http.NewRequest(spec.Method, base+spec.Path, strings.NewReader(spec.Body))
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range spec.Headers {
		req.Header.Set(key, value)
	}
	resp, err := noRedirects.Do(req)
	if err != nil {
		return observed{Status: -1, Body: err.Error()}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	return observed{Status: resp.StatusCode, ContentType: mediaType, Body: string(body)}
}

func compare(goResp, nodeResp observed, keyOrder bool) string {
	var diffs []string
	if goResp.Status != nodeResp.Status {
		diffs = append(diffs, fmt.Sprintf("status go=%d node=%d", goResp.Status, nodeResp.Status))
	}
	if goResp.ContentType != nodeResp.ContentType {
		diffs = append(diffs, fmt.Sprintf("content-type go=%q node=%q", goResp.ContentType, nodeResp.ContentType))
	}
	if !sameBody(goResp, nodeResp, keyOrder) {
		diffs = append(diffs, fmt.Sprintf("body go=%s node=%s", strconv.Quote(goResp.Body), strconv.Quote(nodeResp.Body)))
	}
	return strings.Join(diffs, "; ")
}

// sameBody compares JSON bodies structurally; the trailing newline of
// Go's encoder and the spelling of numbers are not part of the program's
// meaning. keyOrder also compares the order of keys, which the v2 compiler
// keeps as JavaScript does and the original one, with Go maps, sorts.
func sameBody(a, b observed, keyOrder bool) bool {
	if a.ContentType == "application/json" && b.ContentType == "application/json" {
		var av, bv any
		if json.Unmarshal([]byte(a.Body), &av) == nil && json.Unmarshal([]byte(b.Body), &bv) == nil {
			return reflect.DeepEqual(av, bv) && (!keyOrder || slices.Equal(jsonKeys(a.Body), jsonKeys(b.Body)))
		}
	}
	return a.Body == b.Body
}

// jsonKeys lists the keys of every object in a JSON text, in order.
func jsonKeys(body string) []string {
	dec := json.NewDecoder(strings.NewReader(body))
	var keys []string
	var inObject []bool // per open container: an object, whose next string is a key
	expectKey := false
	for {
		tok, err := dec.Token()
		if err != nil {
			return keys
		}
		if d, ok := tok.(json.Delim); ok {
			switch d {
			case '{':
				inObject = append(inObject, true)
				expectKey = true
			case '[':
				inObject = append(inObject, false)
				expectKey = false
			default:
				inObject = inObject[:len(inObject)-1]
				expectKey = len(inObject) > 0 && inObject[len(inObject)-1]
			}
			continue
		}
		if expectKey {
			keys = append(keys, tok.(string))
			expectKey = false
			continue
		}
		expectKey = len(inObject) > 0 && inObject[len(inObject)-1]
	}
}

var nodeVersionRE = regexp.MustCompile(`^v(\d+)\.(\d+)`)

// requireNode returns a Node binary that runs .ts files directly (type
// stripping is on by default from Node 23.6), or skips the test.
func requireNode(t *testing.T) string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found; differential tests need Node 23.6 or newer")
	}
	out, err := exec.Command(node, "--version").Output()
	if err != nil {
		t.Skipf("cannot run node: %v", err)
	}
	match := nodeVersionRE.FindStringSubmatch(strings.TrimSpace(string(out)))
	if match == nil {
		t.Skipf("unrecognized node version %q", out)
	}
	major, _ := strconv.Atoi(match[1])
	minor, _ := strconv.Atoi(match[2])
	if major < 23 || (major == 23 && minor < 6) {
		t.Skipf("node %s cannot run TypeScript directly; need 23.6 or newer", strings.TrimSpace(string(out)))
	}
	return node
}

func loadCase(t *testing.T, path string) diffCase {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var spec diffCase
	if err := json.Unmarshal(data, &spec); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return spec
}

func goCmd(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command(goBin(), args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go %v failed: %v\n%s", args, err, out)
	}
}

func goBin() string {
	if path, err := exec.LookPath("go"); err == nil {
		return path
	}
	return filepath.Join(runtime.GOROOT(), "bin", "go")
}

func withoutEnv(env []string, name string) []string {
	out := env[:0:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, name+"=") {
			out = append(out, kv)
		}
	}
	return out
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve repo root")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

// copyCaseExtras copies a case's node_modules into an app directory and,
// for the Go app, its .d.ts files into src.
func copyCaseExtras(t *testing.T, caseDir, appDir string, goApp bool) {
	t.Helper()
	if goApp {
		decls, _ := filepath.Glob(filepath.Join(caseDir, "*.d.ts"))
		for _, d := range decls {
			copyFile(t, d, filepath.Join(appDir, "src", filepath.Base(d)))
		}
	}
	modules := filepath.Join(caseDir, "node_modules")
	if _, err := os.Stat(modules); err != nil {
		return
	}
	err := filepath.WalkDir(modules, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(caseDir, path)
		dst := filepath.Join(appDir, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		copyFile(t, path, dst)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dst, string(data))
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
