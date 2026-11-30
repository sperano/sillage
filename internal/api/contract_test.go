package api

import (
	"bytes"
	"encoding/json"
	"flag"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/sperano/sillage/internal/model"
)

// responsesGolden holds the bodies the handlers answer the web client's
// requests with, besides stories and the overview (which have golden
// files of their own), keyed by path. The web client's tests decode each
// one, so a response shape changed here fails them until the client
// follows:
//
// go test ./internal/api -run TestResponsesGolden -update
const responsesGolden = "../../testdata/fixtures/api/responses.golden.json"

// goldenPerm is the mode of a rewritten golden file.
const goldenPerm = 0o644

var update = flag.Bool("update", false, "rewrite the API responses' golden file")

// contractPaths are the requests whose bodies responsesGolden holds: a
// search with a match and one without, a resolved link, a Kelos Task
// reference resolved to its own story (an image build's), the sources'
// freshness, the frontend's configuration, the deliveries of a task with
// some and of one with none, and the costs of a task with mixed models and
// of one with unknown prices and late usage.
var contractPaths = []string{
	"/api/v1/search?q=retry",
	"/api/v1/search?q=nothing-matches",
	"/api/v1/resolve?url=" + url.QueryEscape("https://github.example.com/example-org/widgets/pull/7"),
	"/api/v1/resolve?url=" + url.QueryEscape("agents/img-widgets-0a1b2c3d"),
	"/api/v1/coverage",
	"/api/v1/config",
	"/api/v1/deliveries/task/vikunja.example.com/102",
	"/api/v1/deliveries/task/vikunja.example.com/101",
	"/api/v1/cost/task/vikunja.example.com/301",
	"/api/v1/cost/task/vikunja.example.com/302",
}

// contractUsage is the usage feed the cost responses report on: on, since
// the telemetry started.
var contractUsage = UsageConfig{On: true, Since: time.Date(2026, time.November, 22, 18, 0, 0, 0, time.UTC)}

// contractConsoles is the Kelos console the configuration names, for the
// fixture stories' cluster.
var contractConsoles = map[string]string{"cluster-a": "https://kelos.example.com"}

// contractOff are the sources the freshness says are off: GitHub, whose
// token is missing, and the collector's as a whole, whose instance the
// configuration does not name.
var contractOff = []OffSource{
	{Source: model.SourceGitHub, Instance: "github.example.com", Reason: "github: SILLAGE_GITHUB_TOKEN is not set"},
	{Source: model.SourceKelos, Reason: "the collector is off: SILLAGE_KELOS_CLUSTER is not set"},
}

func TestResponsesGolden(t *testing.T) {
	h := New(Config{Store: newFakeStore(t), KelosConsoles: contractConsoles, Off: contractOff, Usage: contractUsage})
	bodies := make(map[string]json.RawMessage, len(contractPaths))
	for _, p := range contractPaths {
		var body json.RawMessage
		decode(t, get(t, h, p), &body)
		bodies[p] = body
	}
	got, err := json.MarshalIndent(bodies, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if *update {
		if err := os.WriteFile(responsesGolden, got, goldenPerm); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(responsesGolden)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("responses differ from %s (run with -update, then update web/src/lib/api.ts):\n%s",
			responsesGolden, got)
	}
}
