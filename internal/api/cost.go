package api

import (
	"net/http"

	"github.com/sperano/sillage/internal/cost"
	"github.com/sperano/sillage/internal/model"
)

// cost answers a root's estimated API-equivalent cost: its story's runs,
// priced from the usage events the store holds of them.
func (a *api) cost(r *http.Request, root model.Root) (any, error) {
	story, err := a.cfg.Store.Story(r.Context(), root)
	if err != nil {
		return nil, err
	}
	u, err := a.cfg.Store.UsageOf(r.Context(), story)
	if err != nil {
		return nil, err
	}
	feed := cost.Feed{On: a.cfg.Usage.On, ReadThrough: u.ReadThrough}
	if since := a.cfg.Usage.Since; !since.IsZero() {
		since = since.UTC()
		feed.Since = &since
	}
	return cost.Compute(a.prices, cost.Input{Story: story, Events: u.Events, Pods: u.Pods, Feed: feed}), nil
}
