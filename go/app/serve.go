package app

import (
	"github.com/ai-npee/compare-figure/go/distribution"
	"github.com/ai-npee/compare-figure/go/render"
	"github.com/ai-npee/compare-figure/go/runner"
	"github.com/ai-npee/compare-figure/go/web"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func serveCLI(ctx context.Context, args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(errOut)
	address := fs.String("listen", "127.0.0.1:8090", "listen IP:port (default loopback; non-loopback exposes the local helper)")
	state := fs.String("state-dir", "", "private helper state directory (default user config directory/compare-figure/web)")
	config := fs.String("config", "", "one local JSON/YAML configuration file (default STATE/runner.yaml)")
	resource := fs.String("resource-root", "", "runtime resources for runner execution and environment probe")
	mode := fs.String("drawing-mode", "luadraw", "environment probe drawing mode")
	webRoot := fs.String("web-root", "", "optional built web console directory to serve (must contain index.html; build it with pnpm build)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return writeError(out, err, 2)
	}
	if fs.NArg() != 0 {
		return writeError(out, fmt.Errorf("unexpected arguments: %v", fs.Args()), 2)
	}
	host, _, err := net.SplitHostPort(*address)
	ip := net.ParseIP(host)
	if err != nil || ip == nil || (!ip.IsLoopback() && !ip.IsUnspecified()) {
		return writeError(out, errors.New("serve --listen requires a loopback IP:port or explicit 0.0.0.0/:: wildcard"), 2)
	}
	publicListen := ip.IsUnspecified()
	selected, err := render.NormalizeMode(*mode)
	if err != nil {
		return writeError(out, err, 2)
	}
	if *state == "" {
		base, e := os.UserConfigDir()
		if e != nil {
			return writeError(out, e, 2)
		}
		*state = filepath.Join(base, "compare-figure", "web")
	}
	if *config == "" {
		*config = filepath.Join(*state, "runner.yaml")
	}
	// An optional console bundle is pinned to one built directory. The helper
	// only ever serves its index.html and whitelisted assets/, so the Vite
	// source checkout is rejected here instead of being published by mistake.
	if *webRoot != "" {
		abs, err := filepath.Abs(*webRoot)
		if err != nil {
			return writeError(out, errors.New("serve --web-root must be an absolute or relative directory"), 2)
		}
		if err = web.ValidateUIRoot(abs); err != nil {
			return writeError(out, fmt.Errorf("serve --web-root: %w", err), 2)
		}
		*webRoot = abs
	}
	// Resolve the resource root once. Both the environment probe and every
	// background runner execution use this fixed local directory.
	resourceRoot, err := distribution.FindRoot(*resource)
	if err != nil {
		return writeError(out, err, 2)
	}
	listener, err := net.Listen("tcp", *address)
	if err != nil {
		return writeError(out, err, 2)
	}
	defer listener.Close()
	origin := "http://" + listener.Addr().String()
	service, err := web.New(web.Options{
		StateDir:     *state,
		ConfigPath:   *config,
		Origin:       origin,
		ResourceRoot: resourceRoot,
		UIRoot:       *webRoot,
		Context:      ctx,
		Runner:       runner.Run,
		Environment: func(probeCtx context.Context) (map[string]any, error) {
			return render.Probe(probeCtx, resourceRoot, selected)
		},
	})
	if err != nil {
		return writeError(out, errors.New("cannot initialize local helper; check state/config paths and permissions"), 2)
	}
	defer service.Close()
	server := &http.Server{Handler: service, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	// This is local startup output, not an HTTP response. Never put the token in
	// a URL, cookie, query string or persistent configuration file.
	startup := map[string]any{
		"version":                    web.Version,
		"ok":                         true,
		"url":                        origin,
		"access_token":               service.Token(),
		"auth":                       "Authorization: Bearer <access_token>",
		"runner_execution":           true,
		"runner":                     "real",
		"event_stream":               "helper-status-summary",
		"production_transcript_view": false,
		"ui":                         service.HasUI(),
	}
	if service.HasUI() {
		// The console document is public on the loopback origin; /api/v1 still
		// needs the bearer token, which is never part of a URL.
		startup["ui_url"] = origin + "/"
	}
	if publicListen {
		startup["network_warning"] = "WARNING: helper is listening on a non-loopback address; local runner execution, configuration and artifacts may be reachable from the network. Restrict access with a firewall or trusted network."
	}
	emit(out, startup)
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	select {
	case <-ctx.Done():
		httpCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err = server.Shutdown(httpCtx)
		cancel()
		if err != nil {
			_ = server.Close()
		}
		// Cancel active runner contexts and wait for their goroutines before the
		// private stores are closed.
		runCtx, cancelRun := context.WithTimeout(context.Background(), 30*time.Second)
		shutdownErr := service.Shutdown(runCtx)
		cancelRun()
		<-done
		if shutdownErr != nil {
			return writeError(out, errors.New("local helper shutdown did not finish"), 2)
		}
		return 0
	case err = <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return 0
		}
		return writeError(out, errors.New("local helper HTTP server stopped"), 2)
	}
}
