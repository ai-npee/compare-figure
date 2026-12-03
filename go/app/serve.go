package app

import (
	"compare-figure/distribution"
	"compare-figure/render"
	"compare-figure/runner"
	"compare-figure/web"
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
	address := fs.String("listen", "127.0.0.1:8090", "loopback IP:port (port 0 selects a free port)")
	state := fs.String("state-dir", "", "private helper state directory (default user config directory/compare-figure/web)")
	config := fs.String("config", "", "one local JSON/YAML configuration file (default STATE/runner.yaml)")
	resource := fs.String("resource-root", "", "runtime resources for runner execution and environment probe")
	mode := fs.String("drawing-mode", "luadraw", "environment probe drawing mode")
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
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		return writeError(out, errors.New("serve --listen requires a loopback IP:port"), 2)
	}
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
	emit(out, map[string]any{
		"version":                    web.Version,
		"ok":                         true,
		"url":                        origin,
		"access_token":               service.Token(),
		"auth":                       "Authorization: Bearer <access_token>",
		"runner_execution":           true,
		"runner":                     "real",
		"event_stream":               "helper-status-summary",
		"production_transcript_view": false,
	})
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
