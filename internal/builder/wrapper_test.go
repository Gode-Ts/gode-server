package builder_test

import (
	"strings"
	"testing"

	"github.com/Gode-Ts/gode-server/internal/builder"
	"github.com/Gode-Ts/gode-server/internal/config"
)

func TestGeneratePreludeIncludesFlatContextFields(t *testing.T) {
	cfg := config.Default()
	cfg.Server.Context.Headers = []string{"authorization"}
	cfg.Server.Context.Query = []string{"page"}
	cfg.Server.Context.Cookies = []string{"session"}
	cfg.Server.Resources = map[string]config.Resource{
		"users": {Prefix: "/users", Routes: []config.Route{{Method: "GET", Path: "/:id", Handler: "getUser"}}},
	}

	got := builder.GeneratePrelude(cfg)
	if !strings.Contains(got, "declare type GodeContext = {") {
		t.Fatalf("prelude should declare ambient runtime types:\n%s", got)
	}
	for _, want := range []string{"paramId: string", "queryPage: string", "headerAuthorization: string", "cookieSession: string"} {
		if !strings.Contains(got, want) {
			t.Fatalf("prelude missing %q:\n%s", want, got)
		}
	}
}

func TestGenerateWrapperContainsMiddlewareOrderAndHandlerCall(t *testing.T) {
	cfg := config.Default()
	cfg.Server.Middlewares = []string{"requestLogger"}
	cfg.Server.Context.Headers = []string{"authorization"}
	cfg.Server.Context.Query = []string{"page"}
	cfg.Server.Context.Cookies = []string{"session"}
	cfg.Server.Resources = map[string]config.Resource{
		"users": {
			Prefix:      "/users",
			Middlewares: []string{"requireAuth"},
			Routes: []config.Route{{
				Method:      "GET",
				Path:        "/:id",
				Handler:     "getUser",
				Middlewares: []string{"auditUserRead"},
			}},
		},
	}
	src, err := builder.GenerateWrapper(cfg, "127.0.0.1", 3000)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`runtime "github.com/Gode-Ts/gode-runtime"`,
		"type GodeContext struct {",
		"runtime.BaseContext",
		"type GodeResponse = runtime.GodeResponse",
		"type GodeMiddlewareResult = runtime.MiddlewareResultFor[GodeContext]",
		"var routes = []runtime.RouteFor[GodeContext]{",
		"func main()",
		"runtime.ListenAndServeFor(runtime.ServerConfigFor[GodeContext]{",
		"BuildContext: buildGodeContext,",
		"runtime.BuildBaseContextWithOptions(request, params, runtime.ContextOptions{",
		"RequestID:           true,",
		"Body:                true,",
		"QueryPage:           true,",
		"HeaderAuthorization: true,",
		"CookieSession:       true,",
		`Handler: GetUser`,
		`Middlewares: []runtime.MiddlewareFuncFor[GodeContext]{RequestLogger, RequireAuth, AuditUserRead}`,
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("wrapper missing %q:\n%s", want, src)
		}
	}
	for _, disallowed := range []string{"func matchRoute(", "func writeGodeResponse("} {
		if strings.Contains(src, disallowed) {
			t.Fatalf("wrapper should not embed runtime helper %q:\n%s", disallowed, src)
		}
	}
}

func TestGenerateWrapperForGopressUsesBuildGopressApp(t *testing.T) {
	cfg := config.Default()
	cfg.Framework = "gopress"
	src, err := builder.GenerateWrapper(cfg, "127.0.0.1", 3000)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"github.com/Gode-Ts/gopress"`,
		"gopress.ListenAndServe(gopress.ServerConfig{",
		"App:  BuildGopressApp(),",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("gopress wrapper missing %q:\n%s", want, src)
		}
	}
	if strings.Contains(src, "github.com/Gode-Ts/gode-runtime") {
		t.Fatalf("gopress wrapper should not import gode-runtime:\n%s", src)
	}
}

func TestGenerateWrapperForGonextServesTheApp(t *testing.T) {
	cfg := config.Default()
	cfg.Framework = "gonext"
	src, err := builder.GenerateWrapper(cfg, "0.0.0.0", 8080)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"github.com/Gode-Ts/gonext"`,
		"app := gonext.New()",
		"BuildGonextApp(app)",
		`app.ListenAndServe(gonext.ServerConfig{Host: "0.0.0.0", Port: 8080})`,
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("gonext wrapper missing %q:\n%s", want, src)
		}
	}
	if strings.Contains(src, "gode-runtime") || strings.Contains(src, "gopress") {
		t.Fatalf("gonext wrapper should use only gonext:\n%s", src)
	}
}
