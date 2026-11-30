package main

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/sperano/sillage/internal/api"
	"github.com/sperano/sillage/internal/collector"
	"github.com/sperano/sillage/internal/collector/collectortest"
	"github.com/sperano/sillage/internal/ingest/marker"
	"github.com/sperano/sillage/internal/model"
	"github.com/sperano/sillage/internal/model/storytest"
	"github.com/sperano/sillage/internal/overview"
	"github.com/sperano/sillage/internal/reconcile"
	"github.com/sperano/sillage/internal/source/github"
	"github.com/sperano/sillage/internal/source/kelos"
	"github.com/sperano/sillage/internal/source/vikunja"
	"github.com/sperano/sillage/internal/store"
)

func TestNewAPI(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want map[string]string
	}{
		{"no console", nil, map[string]string{}},
		{"kelos console", map[string]string{
			kelosConsoleURLEnv: "https://kelos.example.com", kelos.EnvCluster: "cluster-a",
		}, map[string]string{"cluster-a": "https://kelos.example.com"}},
		{"kelos console without a cluster", map[string]string{kelosConsoleURLEnv: "https://kelos.example.com"},
			map[string]string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newAPI(func(key string) string { return tt.env[key] }, nil, nil, api.UsageConfig{})
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/config", nil))
			var got api.ConfigResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("GET /api/v1/config: %v (%s)", err, rec.Body)
			}
			if !maps.Equal(got.KelosConsoles, tt.want) {
				t.Errorf("consoles = %v, want %v", got.KelosConsoles, tt.want)
			}
		})
	}
}

func TestKelosConsoles(t *testing.T) {
	const cluster = "cluster-a"
	tests := []struct {
		name    string
		url     string
		want    map[string]string
		wantErr bool
	}{
		{"unset", "", nil, false},
		{"https", " https://kelos.example.com/ ", map[string]string{cluster: "https://kelos.example.com/"}, false},
		{"http with a path", "http://kelos.example.com/console", map[string]string{cluster: "http://kelos.example.com/console"}, false},
		{"no scheme", "kelos.example.com", nil, true},
		{"javascript", "javascript:alert(1)", nil, true},
		{"no host", "https:///console", nil, true},
		{"a query", "https://kelos.example.com/?tab=logs", nil, true},
		{"a fragment", "https://kelos.example.com/#logs", nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := map[string]string{kelosConsoleURLEnv: tt.url, kelos.EnvCluster: " " + cluster + " "}
			got, err := kelosConsoles(func(key string) string { return env[key] })
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, want error %v", err, tt.wantErr)
			}
			if !maps.Equal(got, tt.want) {
				t.Errorf("consoles = %v, want %v", got, tt.want)
			}
		})
	}
}

// The edge-case corpus as the collection loop reads it: the fabricated
// responses of each story's sources, and the Vikunja project its task is
// listed in.
const (
	corpusFixtures = "../../testdata/fixtures"
	corpusProject  = 1
	// overviewPath is the overview's route.
	overviewPath = "/api/v1/overview"
	// hoursPerDay counts the windows of a day the overview is asked for.
	hoursPerDay = 24
)

// corpusUpdated is when the project listing says each corpus task last
// changed.
var corpusUpdated = time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

// corpusProjects lists task, when set, as changed in corpusProject.
type corpusProjects struct{ task *model.TaskKey }

func (p corpusProjects) ChangedTasks(_ context.Context, project int64, _ time.Time) ([]vikunja.TaskChange, error) {
	if p.task == nil || project != corpusProject {
		return nil, nil
	}
	return []vikunja.TaskChange{{ID: p.task.ID, Updated: corpusUpdated}}, nil
}

// corpusCollectorConfig is the collector configuration the corpus's
// responses follow.
func corpusCollectorConfig() collector.Config {
	return collector.Config{
		VikunjaInstance: collectortest.VikunjaHost, VikunjaServiceAccount: collectortest.ServiceAccount,
		VikunjaAgentUsers: []string{collectortest.Agent},
		Kelos:             collectortest.KelosConfig(),
		GitHubInstance:    collectortest.GitHubHost,
		Workspaces:        map[string]github.Repository{collectortest.Workspace: collectortest.Repo},
		KelosTaskTTL:      collector.DefaultKelosTaskTTL,
	}
}

// collectCorpusStory runs one cycle of the collection loop over st, the
// story's responses read by the real clients: Kelos names the roots its
// runs point to, and the project listing the story's task. Reads of the
// other roots the runs name fail, as a source without them would answer,
// and are logged; any other request refused fails the test.
func collectCorpusStory(t *testing.T, st *store.Store, story collectortest.Story) {
	t.Helper()
	cl := collectortest.New(t, corpusFixtures, story.Dirs, collectortest.Report{Elsewhere: t.Logf, Broken: t.Errorf})
	cfg := reconcile.DefaultConfig()
	cfg.VikunjaProjects = []int64{corpusProject}
	src := reconcile.Sources{
		Sources:  collector.Sources{Vikunja: cl.Vikunja, Kelos: cl.Kelos, GitHub: cl.GitHub},
		Projects: corpusProjects{task: story.Root.Task},
	}
	runCycle(t, st, cfg, corpusCollectorConfig(), src)
}

// checkRootCollected fails the test unless st holds story's root with the
// runs, events and pull requests the collector assembles of it from the
// same responses, every request of which must be the story's. It asks for
// no repository besides those the runs name, as the loop does.
func checkRootCollected(t *testing.T, st *store.Store, story collectortest.Story) {
	t.Helper()
	cl := collectortest.New(t, corpusFixtures, story.Dirs, collectortest.Report{Elsewhere: t.Errorf, Broken: t.Errorf})
	c, err := collector.New(corpusCollectorConfig(), collector.Sources{
		Vikunja: cl.Vikunja, Kelos: cl.Kelos, GitHub: cl.GitHub,
	})
	if err != nil {
		t.Fatal(err)
	}
	want, err := c.Collect(t.Context(), story.Root)
	if err != nil {
		t.Fatal(err)
	}
	if len(want.Story.Events)+len(want.Story.Runs) == 0 {
		t.Fatalf("the collector assembles no event nor run of %s", rootKey(story.Root))
	}
	got, err := st.Story(t.Context(), story.Root)
	if err != nil {
		t.Fatalf("%s is not stored: %v", rootKey(story.Root), err)
	}
	if g, w := recordKeys(got.Records), recordKeys(want.Story.Records); !slices.Equal(g, w) {
		t.Errorf("%s stored with\n%v\nwant the collector's\n%v", rootKey(story.Root), g, w)
	}
}

// recordKeys returns the keys of recs' runs, events and pull requests,
// sorted. An event the source gives no id is named by its source and kind:
// its fingerprint holds when it was observed, which differs from one read
// to the next.
func recordKeys(recs model.Records) []string {
	var keys []string
	for _, r := range recs.Runs {
		keys = append(keys, r.Key.Ref().String())
	}
	for _, e := range recs.Events {
		if e.IDKind == model.IDFingerprint {
			keys = append(keys, string(model.RefEvent)+":"+string(e.Source)+"/"+e.Instance+" "+string(e.Kind))
			continue
		}
		keys = append(keys, e.Ref().String())
	}
	for _, p := range recs.PullRequests {
		keys = append(keys, p.Key.Ref().String())
	}
	slices.Sort(keys)
	return keys
}

// checkPullRequestsCollected fails the test unless st holds every pull
// request of corpus story name, and only those: the loop finds the
// repository of each, whether or not a run's label names it.
func checkPullRequestsCollected(t *testing.T, st *store.Store, name string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(corpusFixtures, "stories", name, "input.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Root         model.Root          `json:"root"`
		PullRequests []model.PullRequest `json:"pullRequests"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	got, err := st.Story(t.Context(), fixture.Root)
	if err != nil {
		t.Fatal(err)
	}
	if g, w := prKeys(got.PullRequests), prKeys(fixture.PullRequests); !slices.Equal(g, w) {
		t.Errorf("%s stored with pull requests %v, want the story's %v", rootKey(fixture.Root), g, w)
	}
}

// prKeys returns the keys of prs, sorted.
func prKeys(prs []model.PullRequest) []string {
	keys := []string{}
	for _, p := range prs {
		keys = append(keys, p.Key.String())
	}
	slices.Sort(keys)
	return keys
}

// liveChecks are what the overview served from a collected corpus story
// must show beyond what the stored stories build, by story; rowsIn asks
// the API for the rows of the hour from an RFC 3339 time.
var liveChecks = map[string]func(t *testing.T, rowsIn func(from string) []overview.Row){
	// No label of a run names the repository: the announced Task name's
	// project does.
	"second-pr-after-close": func(t *testing.T, rowsIn func(string) []overview.Row) {
		got := rowPRs(t, rowsIn("2026-03-13T09:00:00Z"), "vikunja.example.com/tasks/108")
		if want := []int{62, 63}; !slices.Equal(got, want) {
			t.Errorf("task 108's pull requests = %v, want the closed one and its successor %v", got, want)
		}
	},
	"failed-run-retry": func(t *testing.T, rowsIn func(string) []overview.Row) {
		got := rowRuns(t, rowsIn("2026-03-05T14:00:00Z"), "vikunja.example.com/tasks/104")
		if want := []string{"00000000-0000-4000-8000-00000000104a", "00000000-0000-4000-8000-00000000104b"}; !slices.Equal(got, want) {
			t.Errorf("task 104's runs = %v, want the failure and its retry %v", got, want)
		}
	},
}

// rowRuns returns the run UIDs of the row of root key, failing the test
// without one.
func rowRuns(t *testing.T, rows []overview.Row, key string) []string {
	t.Helper()
	for _, row := range rows {
		if rootKey(row.Root) != key {
			continue
		}
		uids := []string{}
		for _, r := range row.Runs {
			uids = append(uids, r.Key.UID)
		}
		return uids
	}
	t.Fatalf("no row of %s", key)
	return nil
}

// rowPRs returns the pull request numbers of the row of root key, sorted,
// failing the test without one.
func rowPRs(t *testing.T, rows []overview.Row, key string) []int {
	t.Helper()
	for _, row := range rows {
		if rootKey(row.Root) == key {
			numbers := []int{}
			for _, p := range row.PullRequests {
				numbers = append(numbers, p.Key.Number)
			}
			slices.Sort(numbers)
			return numbers
		}
	}
	t.Fatalf("no row of %s", key)
	return nil
}

func rootKey(root model.Root) string {
	return root.Ref().ID
}

// TestOverviewOverTheCollectedCorpus runs the collection loop over each
// story of the edge-case corpus into PostgreSQL, then asks GET
// /api/v1/overview for every hour of the stored records' days. The loop
// stores each story's root with what the collector assembles of it. The
// API serves the overview of the stories the store holds, read whole: Activity, over
// what the loop committed, misses nothing a row needs; a walk of its
// cursors, one row a page, gives the same rows; and every row of a window
// that ends a Task TTL before the loop's read says its history is
// missing, since the loop first read Kelos months after the corpus. A
// window after that (the records the read observed, today) is covered.
func TestOverviewOverTheCollectedCorpus(t *testing.T) {
	for _, name := range storytest.Names() {
		t.Run(name, func(t *testing.T) {
			st := newTestStore(t)
			ttlCutoff := time.Now().Add(-collector.DefaultKelosTaskTTL)
			collectCorpusStory(t, st, collectortest.Stories[name])
			checkRootCollected(t, st, collectortest.Stories[name])
			checkPullRequestsCollected(t, st, name)
			srv := httptest.NewServer(newAPI(func(string) string { return "" }, st, nil, api.UsageConfig{}))
			t.Cleanup(srv.Close)
			stories := storedStories(t, st)
			for _, w := range hoursOf(stories) {
				got := servedOverview(t, srv.URL, w, api.MaxOverviewLimit, "")
				if g, want := mustJSON(t, got), mustJSON(t, builtOverview(t, w, stories)); g != want {
					t.Errorf("window %s: served\n%s\nwant the stored stories'\n%s", w.From, g, want)
				}
				checkCursorWalk(t, srv.URL, w, got.Rows)
				if w.To.After(ttlCutoff) {
					continue
				}
				for _, row := range got.Rows {
					if !row.MissingHistory {
						t.Errorf("window %s: %s reads as complete before the Task TTL", w.From, rootKey(row.Root))
					}
				}
			}
			if check, ok := liveChecks[name]; ok {
				check(t, func(from string) []overview.Row {
					start, err := time.Parse(time.RFC3339, from)
					if err != nil {
						t.Fatal(err)
					}
					w := overview.Window{From: start, To: start.Add(time.Hour)}
					return servedOverview(t, srv.URL, w, api.MaxOverviewLimit, "").Rows
				})
			}
		})
	}
}

// TestPhasesOverTheCollectedCorpus records each corpus story's phase
// markers, unjoined, before the collection loop has read anything, as a
// pod reports them before sillage sees its Task; the loop's commit joins
// them, and the stored story keeps the invariant its story exists for.
func TestPhasesOverTheCollectedCorpus(t *testing.T) {
	for _, name := range storytest.Names() {
		story := collectortest.Stories[name]
		markers := collectortest.Markers(t, corpusFixtures, story.Dirs)
		if len(markers) == 0 {
			continue
		}
		t.Run(name, func(t *testing.T) {
			st := newTestStore(t)
			for _, m := range markers {
				m.Join = nil
				if got, err := st.RecordMarker(t.Context(), m, marker.PerPodLimit); err != nil || got != store.MarkerStored {
					t.Fatalf("marker %s %s: %s, %v", m.Report.Span, m.Report.Edge, got, err)
				}
			}
			collectCorpusStory(t, st, story)
			stored, err := st.Story(t.Context(), story.Root)
			if err != nil {
				t.Fatal(err)
			}
			storytest.Check(t, name, stored)
		})
	}
}

// storedStories reads every stored root's whole story, as the single-task
// page does.
func storedStories(t *testing.T, st *store.Store) []overview.Input {
	t.Helper()
	roots, err := st.SearchRoots(t.Context(), store.RootQuery{Limit: store.MaxSearchLimit})
	if err != nil {
		t.Fatal(err)
	}
	out := make([]overview.Input, 0, len(roots))
	for _, r := range roots {
		story, err := st.Story(t.Context(), r.Root)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, overview.Input{Root: r.Root, Title: r.Title, Records: story.Records})
	}
	return out
}

// hoursOf returns each hour of the UTC days the stories' events and runs
// fall on, in order.
func hoursOf(stories []overview.Input) []overview.Window {
	var days []time.Time
	add := func(t time.Time, ok bool) {
		if d := t.UTC().Truncate(hoursPerDay * time.Hour); ok && !slices.ContainsFunc(days, d.Equal) {
			days = append(days, d)
		}
	}
	for _, s := range stories {
		for _, e := range s.Records.Events {
			add(e.Time(), true)
		}
		for _, r := range s.Records.Runs {
			add(r.Interval.Start.Time())
			add(r.Interval.End.Time())
		}
	}
	slices.SortFunc(days, time.Time.Compare)
	var out []overview.Window
	for _, d := range days {
		for h := range hoursPerDay {
			from := d.Add(time.Duration(h) * time.Hour)
			out = append(out, overview.Window{From: from, To: from.Add(time.Hour)})
		}
	}
	return out
}

// builtOverview is the overview of w over stories, on one page.
func builtOverview(t *testing.T, w overview.Window, stories []overview.Input) overview.Page {
	t.Helper()
	rows, err := overview.Build(w, stories)
	if err != nil {
		t.Fatal(err)
	}
	page, err := overview.Paginate(w, rows, overview.Filter{}, "", api.MaxOverviewLimit)
	if err != nil {
		t.Fatal(err)
	}
	return page
}

// servedOverview asks the API at base for a page of w's overview.
func servedOverview(t *testing.T, base string, w overview.Window, limit int, after string) overview.Page {
	t.Helper()
	q := url.Values{
		"from": {w.From.Format(time.RFC3339)}, "to": {w.To.Format(time.RFC3339)}, "limit": {strconv.Itoa(limit)},
	}
	if after != "" {
		q.Set("after", after)
	}
	resp, err := http.Get(base + overviewPath + "?" + q.Encode())
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %s", overviewPath, resp.Status)
	}
	var page overview.Page
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		t.Fatal(err)
	}
	return page
}

// checkCursorWalk follows w's cursors one row a page: it gives rows, in
// order, each page counting them all.
func checkCursorWalk(t *testing.T, base string, w overview.Window, rows []overview.Row) {
	t.Helper()
	walked := []overview.Row{}
	for after := ""; ; {
		page := servedOverview(t, base, w, 1, after)
		if page.Total != len(rows) {
			t.Errorf("window %s: total %d, want %d", w.From, page.Total, len(rows))
		}
		walked = append(walked, page.Rows...)
		if page.Next == "" || len(walked) > len(rows) {
			break
		}
		after = page.Next
	}
	if g, want := mustJSON(t, walked), mustJSON(t, rows); len(walked) != len(rows) || g != want {
		t.Errorf("window %s: walked rows\n%s\nwant\n%s", w.From, g, want)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
