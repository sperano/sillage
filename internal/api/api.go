package api

import (
	"context"
	"net/http"
	"time"

	"github.com/sperano/sillage/internal/cost"
	"github.com/sperano/sillage/internal/model"
	"github.com/sperano/sillage/internal/store"
)

// Prefix starts every API path. Every path under it is the API's: one no
// route serves is a JSON 404, never the frontend.
const Prefix = "/api/"

// The routes, under /api/v1/.
const (
	RouteTaskStory    = "GET /api/v1/stories/task/{instance}/{id}"
	RouteTaskCoverage = "GET /api/v1/coverage/task/{instance}/{id}"
	// RouteTaskDeliveries lists the webhook deliveries that named a task,
	// apart from its story, whose contract they leave unchanged.
	RouteTaskDeliveries = "GET /api/v1/deliveries/task/{instance}/{id}"
	// RouteTaskCost answers a task's estimated API-equivalent cost, by
	// run, attempt, model, thread and category (internal/cost).
	RouteTaskCost = "GET /api/v1/cost/task/{instance}/{id}"
	// The same of a Kelos Task's story: the attempts of a Task no task
	// started (an image build).
	RouteKelosStory      = "GET /api/v1/stories/kelos/{cluster}/{namespace}/{name}"
	RouteKelosCoverage   = "GET /api/v1/coverage/kelos/{cluster}/{namespace}/{name}"
	RouteKelosDeliveries = "GET /api/v1/deliveries/kelos/{cluster}/{namespace}/{name}"
	RouteKelosCost       = "GET /api/v1/cost/kelos/{cluster}/{namespace}/{name}"
	RouteCoverage        = "GET /api/v1/coverage"
	RouteResolve         = "GET /api/v1/resolve"
	RouteSearch          = "GET /api/v1/search"
	RouteOverview        = "GET /api/v1/overview"
	RouteVersion         = "GET /api/v1/version"
	RouteConfig          = "GET /api/v1/config"
)

const (
	// DefaultTimeout bounds a request when Config.Timeout is zero.
	DefaultTimeout = 30 * time.Second
	// DefaultMaxResponseBytes bounds a response's body when
	// Config.MaxResponseBytes is zero.
	DefaultMaxResponseBytes = 16 * mebibyte
	// MinResponseBytes is the lowest bound Config.MaxResponseBytes takes:
	// every problem body fits in it, the one saying a response exceeds
	// the bound included.
	MinResponseBytes = kibibyte
	kibibyte         = 1 << 10
	mebibyte         = 1 << 20
)

// Config is what the API serves from.
type Config struct {
	// Store is what the API reads. Without one, every endpoint but the
	// version and the config answers 503.
	Store store.Reader
	// Version is the binary's version, as the version endpoint reports it.
	Version string
	// KelosConsoles is the Kelos console's base URL per cluster name, as
	// the config endpoint answers it; without one, runs have no link.
	KelosConsoles map[string]string
	// Off are the sources the collector does not read, as the freshness
	// endpoint answers them.
	Off []OffSource
	// Usage is the usage feed the cost endpoint reports on.
	Usage UsageConfig
	// Timeout bounds each request; DefaultTimeout when zero.
	Timeout time.Duration
	// MaxResponseBytes bounds each response's body;
	// DefaultMaxResponseBytes when zero or less, and raised to
	// MinResponseBytes when positive but lower.
	MaxResponseBytes int
	// Now is the current time, where an overview's window ends by
	// default; time.Now when nil.
	Now func() time.Time
}

// api serves the routes of one Config.
type api struct {
	cfg    Config
	prices *cost.Table
}

// New returns the API's handler, which serves every path under Prefix.
func New(cfg Config) http.Handler {
	if cfg.Timeout <= 0 {
		cfg.Timeout = DefaultTimeout
	}
	switch {
	case cfg.MaxResponseBytes <= 0:
		cfg.MaxResponseBytes = DefaultMaxResponseBytes
	case cfg.MaxResponseBytes < MinResponseBytes:
		cfg.MaxResponseBytes = MinResponseBytes
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	a := &api{cfg: cfg, prices: cost.MustDefaultTable()}
	mux := http.NewServeMux()
	for _, rr := range []struct {
		task, kelos string
		e           rootEndpoint
	}{
		{RouteTaskStory, RouteKelosStory, a.story},
		{RouteTaskCoverage, RouteKelosCoverage, a.coverage},
		{RouteTaskDeliveries, RouteKelosDeliveries, a.deliveries},
		{RouteTaskCost, RouteKelosCost, a.cost},
	} {
		a.handle(mux, rr.task, a.needStore(rr.e.of(taskRoot)))
		a.handle(mux, rr.kelos, a.needStore(rr.e.of(kelosRoot)))
	}
	a.handle(mux, RouteCoverage, a.needStore(a.freshness))
	a.handle(mux, RouteResolve, a.needStore(a.resolve))
	a.handle(mux, RouteSearch, a.needStore(a.search))
	a.handle(mux, RouteOverview, a.needStore(a.overviewPage))
	a.handle(mux, RouteVersion, a.version)
	a.handle(mux, RouteConfig, a.config)
	a.handle(mux, Prefix, unrouted)
	return noStore(mux)
}

// endpoint answers a request with the value to send as JSON, or an error
// that problemOf turns into a status.
type endpoint func(r *http.Request) (any, error)

// rootEndpoint answers a request about one root.
type rootEndpoint func(r *http.Request, root model.Root) (any, error)

// of is e for the root that parse reads from the request's path.
func (e rootEndpoint) of(parse func(*http.Request) (model.Root, error)) endpoint {
	return func(r *http.Request) (any, error) {
		root, err := parse(r)
		if err != nil {
			return nil, err
		}
		return e(r, root)
	}
}

// handle serves pattern by e, within the request timeout.
func (a *api) handle(mux *http.ServeMux, pattern string, e endpoint) {
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), a.cfg.Timeout)
		defer cancel()
		body, err := e(r.WithContext(ctx))
		if err != nil {
			writeProblem(w, r, err)
			return
		}
		a.writeJSON(w, r, body)
	})
}

// needStore answers 503 when no store is configured, else as e.
func (a *api) needStore(e endpoint) endpoint {
	return func(r *http.Request) (any, error) {
		if a.cfg.Store == nil {
			return nil, problem(http.StatusServiceUnavailable, "no store is configured: nothing is stored")
		}
		return e(r)
	}
}

// unrouted answers a path under Prefix that no route serves: 405 for a
// method the API never serves, else 404.
func unrouted(r *http.Request) (any, error) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return nil, errMethod
	}
	return nil, problem(http.StatusNotFound, "no API route serves "+echo(r.URL.Path))
}

// noStore keeps every API response out of caches: a story changes as the
// collector reads.
func noStore(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		h.ServeHTTP(w, r)
	})
}

// UsageConfig is what the cost endpoint says of the usage feed.
type UsageConfig struct {
	// On says that this process reads usage events into the store.
	On bool
	// Since is when the runners' usage telemetry started: a run that
	// started before it has no events, and says so.
	Since time.Time
}
