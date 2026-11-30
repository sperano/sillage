package reconcile

import (
	"slices"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/sperano/sillage/internal/model"
	"github.com/sperano/sillage/internal/source/kelos"
)

// testBuildName is a fabricated image build's Task name: it names no task.
const testBuildName = "img-widgets-0a1b2c3d"

// buildTask is an image build's Task, which no task started.
func buildTask() kelos.Task {
	start := metav1.NewTime(testStart.Add(time.Minute))
	return kelos.Task{
		ObjectMeta: metav1.ObjectMeta{Name: testBuildName, UID: "uid-build", CreationTimestamp: start},
		Status:     kelos.TaskStatus{Phase: kelos.PhaseRunning, PodName: testBuildName + podSuffix, StartTime: &start},
	}
}

func buildRoot() model.Root {
	return model.Root{Kelos: &model.KelosTaskKey{Cluster: testCluster, Namespace: testNamespace, Name: testBuildName}}
}

func TestKelosTaskRootIsReadFromKelosAlone(t *testing.T) {
	h := newHarness(t, everyCycle)
	h.kelos.set(kelos.Snapshot{Tasks: []kelos.Task{buildTask()}}, nil)
	h.loop.cycle(t.Context())
	h.loop.cycle(t.Context())
	story := h.store.story(t, buildRoot())
	if len(story.Runs) != 1 || story.Runs[0].Key.UID != "uid-build" {
		t.Errorf("runs = %v, want the build's", story.Runs)
	}
	sources := make([]model.Source, 0, len(story.Coverage))
	for _, c := range story.Coverage {
		sources = append(sources, c.Source)
	}
	if !slices.Equal(sources, []model.Source{model.SourceKelos}) {
		t.Errorf("coverage of %v, want Kelos's alone", sources)
	}
	if h.github.fetches != 0 || h.vikunja.count() != 0 {
		t.Errorf("GitHub read %d times, Vikunja %d, want neither: a Kelos Task's story names no branch nor task",
			h.github.fetches, h.vikunja.count())
	}
	for _, kind := range githubTriggers {
		if n := testutil.ToFloat64(h.loop.metrics.githubReads.WithLabelValues(kind)); n != 0 {
			t.Errorf("GitHub reads %s = %v, want none counted", kind, n)
		}
	}
}

func TestKelosTaskRootStateIsKeptUnderItsCluster(t *testing.T) {
	h := newHarness(t, everyCycle)
	h.kelos.set(kelos.Snapshot{Tasks: []kelos.Task{buildTask()}}, nil)
	h.loop.cycle(t.Context())
	cp, ok := h.store.lastCommit(t).Checkpoints[rootKey(buildRoot())]
	if !ok {
		t.Fatalf("no checkpoint %s committed", rootKey(buildRoot()))
	}
	if cp.Source != model.SourceKelos || cp.Instance != testCluster || cp.Root == nil || cp.Root.Ref() != buildRoot().Ref() {
		t.Errorf("checkpoint under %s %s of %v, want under kelos %s, tied to the root", cp.Source, cp.Instance,
			cp.Root, testCluster)
	}
	restarted := h.newLoop(t, everyCycle)
	if err := restarted.load(t.Context()); err != nil {
		t.Fatal(err)
	}
	if st := restarted.roots[buildRoot().Ref()]; st == nil || st.Root.Kelos == nil || *st.Root.Kelos != *buildRoot().Kelos {
		t.Errorf("loaded state = %+v, want the Kelos Task's root back", st)
	}
}

func TestKelosTaskRootHasNoBackstop(t *testing.T) {
	h := newHarness(t, everyCycle)
	st := newRootState(buildRoot())
	if h.loop.backstopDue(st) {
		t.Error("backstopDue() = true for a Kelos Task's root, want false: its story reads no GitHub")
	}
	if !h.loop.backstopDue(newRootState(testRoot())) {
		t.Error("backstopDue() = false for a task never read, want true")
	}
}
