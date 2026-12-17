package supervisor

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Gode-Ts/gode-server/internal/config"
)

// TestMain lets the test binary stand in for an app's binary: with
// GODE_TEST_WORKER set it serves as a worker does, answering with the
// directory it runs in.
func TestMain(m *testing.M) {
	if os.Getenv("GODE_TEST_WORKER") == "1" {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			os.Exit(1)
		}
		if err := os.WriteFile(os.Getenv("GODE_WORKER_HANDSHAKE"), []byte(ln.Addr().String()), 0o644); err != nil {
			os.Exit(1)
		}
		_ = http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			dir, _ := os.Getwd()
			_, _ = io.WriteString(w, dir)
		}))
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// An app of a monorepo runs in its own directory, wherever gode dev
// starts: its public/ and relative paths are the app's.
func TestWorkerRunsInTheAppDirectory(t *testing.T) {
	app := t.TempDir()
	cfg := config.Default()
	cfg.RootDir = app
	if err := os.MkdirAll(cfg.Abs(cfg.Build.WorkDir), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GODE_TEST_WORKER", "1")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w, err := startWorker(ctx, self, cfg, io.Discard, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.stop() }()
	resp, err := http.Get(w.url + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	got, _ := io.ReadAll(resp.Body)
	want, _ := filepath.EvalSymlinks(app)
	if dir, _ := filepath.EvalSymlinks(string(got)); dir != want {
		t.Fatalf("worker ran in %q, want the app directory %q", got, want)
	}
}
