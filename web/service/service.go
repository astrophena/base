// © 2026 Ilya Mateyko. All rights reserved.
// Use of this source code is governed by the ISC
// license that can be found in the LICENSE.md file.

package service

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"net/netip"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"go.astrophena.name/base/cli"
	"go.astrophena.name/base/metrics"
	"go.astrophena.name/base/web"

	"golang.org/x/sync/errgroup"
)

const (
	// DefaultPublicAddr is the default -addr value.
	DefaultPublicAddr = "localhost:3000"
	// DefaultAdminAddr is the default -admin-addr value.
	DefaultAdminAddr = "localhost:3001"
)

// EndpointConfig configures an endpoint's [web.Server]. Set its fields before
// returning it from [PublicService.PublicEndpoint] or [AdminService.AdminEndpoint].
// Each endpoint needs its own mux.
type EndpointConfig struct {
	// CSP selects the Content Security Policy. See web.Server.CSP.
	CSP *web.CSPMux
	// CrossOriginProtection configures CSRF checks.
	// See web.Server.CrossOriginProtection.
	CrossOriginProtection *http.CrossOriginProtection
	// Debuggable adds /debug/ tools. Admin metrics are always enabled.
	Debuggable bool
	// Middleware wraps all routes, including static files, debug tools, and
	// admin metrics. The first entry is outermost.
	Middleware []web.Middleware
	// Mux handles application routes. It must be non-nil for public endpoints.
	// A nil admin mux is created by Run. The admin mux reserves GET /debug/metrics.
	Mux *http.ServeMux
	// StaticFS supplies files from a static directory. See web.Server.StaticFS.
	StaticFS fs.FS
	// TrustedProxies selects which proxies can supply the logged client IP.
	// See web.Server.TrustedProxies.
	TrustedProxies []netip.Prefix
}

// PublicService configures the public HTTP server before it starts.
// A nil configuration disables the server; an error stops startup.
// Authenticate public requests in the application as needed.
type PublicService interface {
	PublicEndpoint(ctx context.Context) (*EndpointConfig, error)
}

// AdminService configures the admin HTTP server before it starts.
// A nil configuration disables the server; an error stops startup.
// Run adds GET /debug/metrics, even when [EndpointConfig.Debuggable] is false.
//
// The reverse proxy must authenticate admin requests and prevent direct access
// to the admin listener, including its metrics and debug routes.
type AdminService interface {
	AdminEndpoint(ctx context.Context) (*EndpointConfig, error)
}

// MetricService registers application metrics before HTTP servers and workers start.
// The same registry is available through [metrics.Get] in their contexts.
type MetricService interface {
	RegisterMetrics(context.Context, *metrics.Registry) error
}

// StatefulService adds the -state-dir flag. SetStateDir receives its value,
// which defaults to an empty string, before other startup work. The service
// must create and check the directory itself.
type StatefulService interface {
	SetStateDir(dir string)
}

// IsActiveChecker reports work that should delay idle shutdown. Run checks it
// every 30 seconds when -exit-idle-time is positive. IsActive must be safe to
// call concurrently with handlers and the worker.
//
// Each new request resets the idle clock, including metrics scrapes. Requests
// already in progress need IsActive to keep the service running. Scraping a
// socket-activated service also starts it.
type IsActiveChecker interface {
	IsActive() bool
}

// ShutdownHook cleans up after all HTTP servers and workers stop. Shutdown
// receives a context with a 30-second timeout that keeps the run context's
// values but ignores its cancellation. Startup failures skip the hook.
type ShutdownHook interface {
	Shutdown(ctx context.Context) error
}

// Run parses flags and runs svc through [cli.Main]. It panics unless svc
// implements [PublicService], [AdminService], or [cli.App].
// Run HTTP services behind a reverse proxy.
//
// The -addr and -admin-addr flags select listeners, defaulting to
// [DefaultPublicAddr] and [DefaultAdminAddr]. They accept the address forms in
// [web.Server.Addr]. A Flags method taking a [flag.FlagSet] pointer adds service
// flags. A positive -exit-idle-time enables idle shutdown; see [IsActiveChecker].
//
// Endpoint methods configure servers before any server or worker starts.
// Then servers and the worker run concurrently. An error cancels the other
// work; a worker returning nil leaves servers running. Run waits for them all
// to stop before calling [ShutdownHook.Shutdown], if implemented.
func Run(svc any) {
	_, isPublic := svc.(PublicService)
	_, isAdmin := svc.(AdminService)
	_, isApp := svc.(cli.App)

	if !isPublic && !isAdmin && !isApp {
		panic("service must implement at least one of: PublicEndpoint, AdminEndpoint, or Run")
	}

	cli.Main(&adapter{
		svc: svc,
	})
}

type adapter struct {
	svc any

	addr         string
	adminAddr    string
	exitIdleTime time.Duration
	stateDir     string

	monitorInterval time.Duration // if zero, defaults to 30s
	lastActivity    atomic.Int64
}

type hasFlags interface {
	Flags(*flag.FlagSet)
}

func (a *adapter) Flags(fs *flag.FlagSet) {
	if s, ok := a.svc.(hasFlags); ok {
		s.Flags(fs)
	}
	// Defaults for local development.
	if _, ok := a.svc.(PublicService); ok {
		fs.StringVar(&a.addr, "addr", DefaultPublicAddr, "Listen on `host:port or Unix socket` for public requests.")
	}
	if _, ok := a.svc.(AdminService); ok {
		fs.StringVar(&a.adminAddr, "admin-addr", DefaultAdminAddr, "Listen on `host:port or Unix socket` for admin requests.")
	}
	if _, ok := a.svc.(StatefulService); ok {
		fs.StringVar(&a.stateDir, "state-dir", "", "Path to the `directory` where to keep state.")
	}
	fs.DurationVar(&a.exitIdleTime, "exit-idle-time", 0, "If non-zero, the service will exit after this duration of inactivity.")
}

func (a *adapter) Run(ctx context.Context) error {
	if s, ok := a.svc.(StatefulService); ok {
		s.SetStateDir(a.stateDir)
	}
	r := new(metrics.Registry)
	if err := web.RegisterMetrics(r); err != nil {
		return fmt.Errorf("register web metrics: %w", err)
	}
	ctx = metrics.Put(ctx, r)
	if s, ok := a.svc.(MetricService); ok {
		if err := s.RegisterMetrics(ctx, r); err != nil {
			return fmt.Errorf("register service metrics: %w", err)
		}
	}

	a.lastActivity.Store(time.Now().Unix())

	if a.exitIdleTime > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		go a.runActivityMonitor(ctx, cancel)
	}

	g, gctx := errgroup.WithContext(ctx)
	var (
		readyWG                   sync.WaitGroup
		publicServer, adminServer *web.Server
	)

	if s, ok := a.svc.(PublicService); ok {
		config, err := s.PublicEndpoint(gctx)
		if err != nil {
			return fmt.Errorf("configuring public endpoint: %w", err)
		}
		if config != nil {
			readyWG.Add(1)
			publicServer = a.newServer(a.addr, config, "public", true, readyWG.Done)
		}
	}

	if s, ok := a.svc.(AdminService); ok {
		config, err := s.AdminEndpoint(gctx)
		if err != nil {
			return fmt.Errorf("configuring admin endpoint: %w", err)
		}
		if config != nil {
			if config.Mux == nil {
				config.Mux = http.NewServeMux()
			}
			if err := mountMetrics(config.Mux, config.Debuggable, r); err != nil {
				return err
			}
			readyWG.Add(1)
			// Prefer the public server for systemd notifications.
			_, hasPublic := a.svc.(PublicService)
			adminServer = a.newServer(a.adminAddr, config, "admin", !hasPublic, readyWG.Done)
		}
	}
	if publicServer != nil {
		g.Go(func() error { return publicServer.ListenAndServe(gctx) })
	}
	if adminServer != nil {
		g.Go(func() error { return adminServer.ListenAndServe(gctx) })
	}

	if s, ok := a.svc.(cli.App); ok {
		g.Go(func() error { return s.Run(gctx) })
	}

	waitErr := g.Wait()

	if shutdown, ok := a.svc.(ShutdownHook); ok {
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if err := shutdown.Shutdown(shutdownCtx); err != nil {
			return errors.Join(waitErr, err)
		}
	}

	return waitErr
}

func (a *adapter) newServer(addr string, config *EndpointConfig, endpoint string, notify bool, readyFunc func()) *web.Server {
	middleware := append([]web.Middleware{a.activityTracker}, config.Middleware...)

	return &web.Server{
		Addr:                  addr,
		Debuggable:            config.Debuggable,
		Mux:                   config.Mux,
		Middleware:            middleware,
		StaticFS:              config.StaticFS,
		CrossOriginProtection: config.CrossOriginProtection,
		CSP:                   config.CSP,
		TrustedProxies:        config.TrustedProxies,
		MetricsEndpoint:       endpoint,
		NotifySystemd:         notify,
		Ready:                 readyFunc,
	}
}

func mountMetrics(mux *http.ServeMux, debuggable bool, r *metrics.Registry) error {
	_, pattern := mux.Handler(&http.Request{
		Method: http.MethodGet,
		URL: &url.URL{
			Path: "/debug/metrics",
		},
	})
	if pattern == "GET /debug/metrics" || pattern == "/debug/metrics" {
		return fmt.Errorf("admin endpoint already handles /debug/metrics")
	}
	mux.Handle("GET /debug/metrics", r.Handler())
	if debuggable {
		web.Debugger(mux).Link("/debug/metrics", "Metrics")
	}
	return nil
}

func (a *adapter) activityTracker(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.lastActivity.Store(time.Now().Unix())
		next.ServeHTTP(w, r)
	})
}

func (a *adapter) runActivityMonitor(ctx context.Context, cancel context.CancelFunc) {
	interval := a.monitorInterval
	if interval == 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if c, ok := a.svc.(IsActiveChecker); ok && c.IsActive() {
				continue
			}

			if time.Since(time.Unix(a.lastActivity.Load(), 0)) > a.exitIdleTime {
				cancel()
				return
			}
		case <-ctx.Done():
			return
		}
	}
}
