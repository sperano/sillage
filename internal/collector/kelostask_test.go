package collector

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sperano/sillage/internal/model"
	"github.com/sperano/sillage/internal/source/kelos"
)

// buildName is a fabricated image build's Task name.
const buildName = "img-widgets-0a1b2c3d"

// kelosTaskCollector returns a collector over snap whose Vikunja and
// GitHub fail if read, at testNow.
func kelosTaskCollector(t *testing.T, snap kelos.Snapshot) *Collector {
	t.Helper()
	c, err := New(testConfig(), Sources{Vikunja: failingVikunja{}, Kelos: fixedKelos{snap}, GitHub: failingGitHub{}})
	if err != nil {
		t.Fatal(err)
	}
	c.now = func() time.Time { return testNow }
	return c
}

func uidsOf(runs []model.Run) []string {
	out := make([]string, 0, len(runs))
	for _, r := range runs {
		out = append(out, r.Key.UID)
	}
	slices.Sort(out)
	return out
}

func TestCollectKelosTaskHoldsEveryAttemptOfItsName(t *testing.T) {
	c := kelosTaskCollector(t, kelos.Snapshot{
		Tasks: []kelos.Task{
			task(buildName, "uid-retry", "", nil, 10, 20),
			task("img-widgets-ffffffff", "uid-other-build", "", nil, 0, 5),
			task("vikunja-widgets-agent-opus-7", "uid-task", "", taskLabels("7"), 0, 5),
		},
		Records: []kelos.TaskRecord{record(buildName, "uid-failed", nil, 0, 5)},
	})
	res, err := c.Collect(t.Context(), kelosRoot(buildName))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := uidsOf(res.Story.Runs), []string{"uid-failed", "uid-retry"}; !slices.Equal(got, want) {
		t.Errorf("runs = %v, want %v: both attempts, two runs, and no other Task's", got, want)
	}
	if len(res.Failures) != 0 {
		t.Errorf("failures = %v, want none: neither Vikunja nor GitHub is read", res.Failures)
	}
	if len(res.Story.Coverage) != 1 {
		t.Fatalf("coverage = %v, want Kelos's alone", res.Story.Coverage)
	}
	if cov := coverageOf(t, res.Story, model.SourceKelos); cov.LastSuccessfulRead == nil ||
		!cov.LastSuccessfulRead.Equal(testNow) {
		t.Errorf("kelos read at %v, want %v", cov.LastSuccessfulRead, testNow)
	}
	if len(res.Story.Correlations) != 0 {
		t.Errorf("correlations = %v, want none: a Task name is the runs' identity here", res.Story.Correlations)
	}
}

func TestRecollectKelosTaskKeepsARunKelosNoLongerLists(t *testing.T) {
	c := kelosTaskCollector(t, kelos.Snapshot{Tasks: []kelos.Task{task(buildName, "uid-retry", "", nil, 10, 20)}})
	gone, err := kelos.Normalize(testConfig().Kelos, kelos.Snapshot{
		Records: []kelos.TaskRecord{record(buildName, "uid-gone", nil, 0, 5)},
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Recollect(t.Context(), kelosRoot(buildName), Kept{Runs: gone.Runs, KelosSince: at(0)})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := uidsOf(res.Story.Runs), []string{"uid-gone", "uid-retry"}; !slices.Equal(got, want) {
		t.Errorf("runs = %v, want %v: the kept attempt stays", got, want)
	}
}

func TestCollectKelosTaskRefusesAnotherNamespace(t *testing.T) {
	c := kelosTaskCollector(t, kelos.Snapshot{})
	for _, key := range []model.KelosTaskKey{
		{Cluster: "cluster-b", Namespace: testNamespace, Name: buildName},
		{Cluster: testCluster, Namespace: "builds", Name: buildName},
	} {
		_, err := c.Collect(t.Context(), model.Root{Kelos: &key})
		want := "collector: Kelos Task " + key.String() + " is not in " + testCluster + "/" + testNamespace
		if err == nil || err.Error() != want {
			t.Errorf("Collect(%s) error = %v, want %q", key, err, want)
		}
	}
}

func TestCollectKelosTaskWithKelosOffSaysSo(t *testing.T) {
	c, err := New(testConfig(), Sources{Vikunja: failingVikunja{}, GitHub: failingGitHub{}})
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Collect(t.Context(), kelosRoot(buildName))
	if err != nil {
		t.Fatal(err)
	}
	cov := coverageOf(t, res.Story, model.SourceKelos)
	if cov.LastSuccessfulRead != nil || len(cov.Notes) != 1 || !strings.HasSuffix(cov.Notes[0], "("+NoClient+")") {
		t.Errorf("kelos coverage = %+v, want no read and the off note naming %q", cov, NoClient)
	}
	if len(res.Story.Runs) != 0 || len(res.Failures) != 0 {
		t.Errorf("runs = %v, failures = %v, want neither", res.Story.Runs, res.Failures)
	}
}
