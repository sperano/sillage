package collector

import (
	"context"
	"fmt"

	"github.com/sperano/sillage/internal/model"
)

// collectKelosTask assembles the story of a Kelos Task that names no task
// nor pull request (an image build): every attempt of its name in its
// namespace, as read and as kept. Neither Vikunja nor GitHub is read:
// nothing in such a story names a task or a branch to read them for.
func (a *assembly) collectKelosTask(ctx context.Context, key model.KelosTaskKey) error {
	a.source(model.SourceKelos)
	if reason, off := a.c.off[model.SourceKelos]; off {
		a.note(model.SourceKelos, offNote(reason))
	} else if key.Cluster != a.cfg.Kelos.Cluster || key.Namespace != a.cfg.Kelos.Namespace {
		return fmt.Errorf("collector: Kelos Task %s is not in %s/%s", key, a.cfg.Kelos.Cluster, a.cfg.Kelos.Namespace)
	}
	a.readKelos(ctx)
	a.keepRuns()
	for _, r := range a.runsWhere(func(r model.Run) bool {
		return r.TaskName == key.Name && r.Key.Namespace == key.Namespace && r.Key.Cluster == key.Cluster
	}) {
		a.addRun(r)
	}
	return nil
}
