# AGENTS.md

Instructions for anyone, human or agent, changing this repository.

## What sillage is

Sillage is a read-only history of what people, agents and automation did on a
task, across Vikunja, Kelos and GitHub: comments, runs, pull requests,
reviews and checks on one timeline, with the evidence
behind each record and the gaps where no source has data.

Sillage observes; it never takes part. It is never in the spawning path: no
webhook, spawner or agent waits on it, so a sillage outage must never block
agent work.

Status: pre-alpha, deployed from `sperano/hollingsworth`; the story page
shows the timeline graph, the event list and the detail panel.

## Layout

| Path | What goes there |
| --- | --- |
| `cmd/sillage/` | The one binary: a server of `GET /healthz`, `GET /metrics`, the read API under `/api/`, the webhook ingest paths under `/ingest/` (answering 503 unless this process's collection loop collects, which takes the reads they ask for from an `ingest.Queue`) and the embedded frontend (its `index.html` for every other `GET` path without a file extension, so client-side routes deep-link), `POST /ingest/marker` with a store, and, with `SILLAGE_DATABASE_URL` set, the collection loop into the store the API reads and, with `SILLAGE_LOKI_URL` and `SILLAGE_USAGE_SINCE` also, the usage feed (`loopStore` adapts `store.Store` to `reconcile.Store`). Only a bad listen address or database fails the start: a source whose configuration is incomplete is off (logged once, never read, named by every root's coverage and the freshness), and so is an endpoint or the whole collector missing its settings. And `sillage story`, which prints one story assembled from the live sources. Flags, configuration, wiring and output only: what a story holds is `internal/collector`'s, what the API answers `internal/api`'s, what a delivery does `internal/ingest`'s. |
| `internal/model/` | Normalized events, runs, entities and links, and coverage; a story's root, a Vikunja task or, for runs no task nor pull request names (an image build), their Kelos Task by name; the phase markers a story's runs were joined, paired into each run's phases; a task's completion at an instant, done or reopened, from its completions and the reads that saw it done or not; the usage events runners export (`UsageEvent`), evidence apart from every story. Source-independent. |
| `internal/model/storytest/` | The invariant each fixture story exists for, asserted by the model's and the collector's tests. |
| `internal/testzone/` | `TestMain` for the packages with golden files: their tests run with `time.Local` seven hours west of UTC, so output that depends on the host's zone fails on every machine. |
| `internal/collector/` | Assembles one story from the live sources: reads, correlations with their evidence and confidence, coverage; and names the roots a Kelos read points to: a run's task, or its own Kelos Task when it names no task nor pull request, whose story is every attempt of its name, read from Kelos alone. Read once, nothing kept: a caller passes what a store kept back in, its phase markers included. |
| `internal/collector/collectortest/` | The real source clients answered from `testdata/fixtures/collector/`'s responses, and which responses each fixture story is assembled from: the collector's tests and `cmd/sillage`'s loop-fed overview test read the same corpus. |
| `internal/source/vikunja/` | Read-only Vikunja client and its normalization into `model`. |
| `internal/source/github/` | Read-only GitHub client (a GitHub App installation, `SILLAGE_GITHUB_APP_ID` / `_APP_INSTALLATION_ID` / `_APP_PRIVATE_KEY`, or else `SILLAGE_GITHUB_TOKEN`, a PAT: exactly one; the App needs Contents, Pull requests, Issues, Checks and Metadata, read-only, and is recommended for its own rate limit and Checks read) and its normalization into `model`; a branch read's ETags, the conditional requests that tell it unchanged, and the client's request count and rate-limit budget; the delivery logs of sillage's own webhooks, and the one request that changes anything on GitHub: asking it to redeliver a delivery sillage lost (Webhooks read and write on the credential). |
| `internal/source/kelos/` | Read-only Kelos Task and TaskRecord reader and watcher (list, then watch with persisted checkpoints), and their normalization into `model`, with the identifier correlations the spawners' correlation annotations (a Task's `Origin`) name. Each Task's `run.observed` names the Task's pod at the time (a TaskRecord's names none): a retried Job has two. |
| `internal/source/loki/` | Read-only Loki client (`SILLAGE_LOKI_URL`, optional `SILLAGE_LOKI_ORG_ID`; the cluster and namespace are the Kelos source's) and the normalization of the OTLP log events Claude Code and Codex pods export into `model.UsageEvent`: both response encodings, pages continued by time, entries without a pod or stream identity counted as malformed, a response whose counts disagree kept with those counts unknown and counted as malformed, absent counters kept nil. |
| `internal/source/htmltext/` | Rendered comment HTML to plain text, shared by the sources that parse comments. |
| `internal/source/kelostext/` | Requests (`/gordon`, `/kelos`) and Kelos start announcements in every form posted, shared by the sources that parse comments. |
| `internal/usagefeed/` | The usage feed: each cycle reads Loki from the stored read-through less an overlap, up to a delay before now, in bounded windows, saves each window, then moves the read-through (`SILLAGE_USAGE_SINCE`, with `SILLAGE_LOKI_URL`, off unless both are set); a failed window leaves the read-through where it was. Its Prometheus metrics. Nothing waits on it. |
| `internal/reconcile/` | The collection loop: which roots to read and when (the roots webhook deliveries name among them, first, capped per cycle), when a root's GitHub side is read (a delivery, a run or task change, the daily ETag backstop, which skips settled roots; a rate-limit reserve for each, the trigger reads it defers owed, and no request while a rate limit is waited out) and when its stored records stand, the back-off of a root whose read could not be saved, one Kelos read per cycle, freshness and gaps per root and source, the deliveries sillage's GitHub webhooks' delivery logs show it lost (`SILLAGE_GITHUB_HOOKS`: redelivered, or else the roots they name read again with a gap), the Prometheus metrics. Talks to the store through its `Store` and `Locker` interfaces, and to what the store recorded of deliveries through `Receipts` (`cmd/sillage`'s `receipts`). |
| `internal/reconcile/pglock/` | The `Locker` as a PostgreSQL session advisory lock: one process collects at a time. |
| `internal/reconcile/storetest/` | The contract of `reconcile.Store`, asserted of the loop tests' fake and, against PostgreSQL, of `cmd/sillage`'s adapter: a store the loop's tests do not model fails it first. |
| `internal/store/` | PostgreSQL persistence of `model` records, checkpoints, coverage, Kelos Task origins (kept on first sight: a TaskRecord does not copy annotations), every pod each run was seen with, and phase markers with their join to a run (by pod, else by Task name and time, else unattached and joined again by each save of Kelos records), usage events (immutable, one row per pod UID, event, stream and sequence, apart from every story; pruned by their own time like markers) and how far the usage feed read, and a story's usage (`UsageOf`); `migrations/` holds the numbered SQL files embedded and applied at startup (add one, never edit one that shipped). |
| `internal/cost/` | A task's estimated API-equivalent cost (never what was billed, nor money saved): `prices.json`, the dated, versioned price table verified against the providers' pricing pages (update its version, `verifiedAt` and entries together, from the official pages only); each usage event deduplicated and attributed to one run (by pod, else by Task name and time, else unattributed), priced by category (uncached input, cache reads, 5m/1h writes, cache writes of unknown TTL, output) at its model, tier and prompt size; totals by run, attempt, model, thread, role, each list partitioning its parent; missing usage or an unknown price is `partial` or `unknown`, never zero; the runners' own reported cost apart. Pure. `costtest/` reads `testdata/fixtures/cost/`. |
| `internal/overview/` | The multi-task overview of a window: one row per root (a task, or a Kelos Task no task started) with its runs, pull requests, review waits and state changes in it, its completion at the window's end when that changed in it, and whether its history is missing; filters and cursor pages. Pure: model records in, rows out. |
| `internal/api/` | The read-only JSON API over `store.Reader`: stories, coverage, the webhook deliveries that named a task (apart from its story, each with the task's next read from its source), the sources' freshness and those that are off, search, link resolution, the overview, a task's cost (`/api/v1/cost/task/{instance}/{id}`, `internal/cost` over the story and its usage), version, and the frontend's configuration (the Kelos console per cluster, from `SILLAGE_KELOS_CONSOLE_URL`). No authentication of its own: `/api/` must stay behind the Authentik forward-auth. Its tests serve every fixture story through a fixture-backed fake reader. |
| `internal/ingest/` | The webhook receiver: `POST /ingest/vikunja` and `POST /ingest/github`, authenticated by their signatures alone (they bypass the forward-auth). Each authenticated attempt is recorded in the store as evidence that sillage received it (`model.Delivery`), with the roots it names, and asks the collector to read them again; no record comes from a payload. `Queue` is the collector loop's end of those requests. |
| `internal/ingest/marker/` | `POST /ingest/marker`, on the in-cluster Service only: the phase markers (`model.Marker`) that wrappers in a Kelos run's pod report, authenticated by a TokenReview of the pod's projected ServiceAccount token (audience `sillage`), the verdict cached by token hash until it expires. The sender is the reviewed pod, never the body. Stored as evidence, apart from every story; it asks for no read. |
| `testdata/fixtures/` | Fabricated source responses and stories, shared by Go and web tests; `overview/`, the overview's set of overlapping stories and its golden overview; `api/`, the API's search, resolve, freshness and configuration bodies. See its README. |
| `web/` | The frontend: Svelte 5 + Vite static single-page application in TypeScript (strict). `web/src/` is the app; `web/*.go` embed its build into the binary. |
| `web/src/app.css` | The one theme: every colour as a token on `:root`, light and redefined for `prefers-color-scheme: dark`, the semantic colours the timeline and the overview share, typography, spacing, the focus ring, form controls and the app shell (header, page widths, `.surface` cards). No colour anywhere else in `web/src` (`npm run lint:colors`); both schemes are contrast-checked by `App.theme.svelte.test.ts`. |
| `web/src/lib/` | The story types (`model.ts`), their key strings (`keys.ts`) and their runtime decoder, the read API client and its search, resolve, freshness and configuration responses' decoder (`decodeApi.ts`), the routes and the router. |
| `web/src/lib/selection.svelte.ts` | The selected event, run, check or review wait (`ItemRef`, `timeline.ts`), one instance shared by the timeline graph, the event list and the detail panel. |
| `web/src/lib/timeline/` | The single-task timeline graph (SVG): lanes, intervals, a run's phases on sub-tracks under its bar, coverage shading, zoom and pan. Layout is pure TypeScript; the components draw it and handle zoom, pan, selection and group expansion. |
| `web/src/lib/overview/` | The multi-task overview: its types and decoder (the Go `overview.Page`), its URL query, what a row says at an instant and at the window's end, its lanes (by task or by executor) and the components that draw them. |
| `web/src/lib/cost/` | A task's cost (the Go `cost.TaskCost`): its types, its strict decoder (note codes checked against `internal/cost/breakdown.go`), and the texts that say a partial estimate is a lower bound and an unknown one is not zero; drawn by `components/Cost*.svelte` in the story page's `#cost` section. |
| `web/src/lib/testing/` | Web test helpers: the golden stories, record builders. |
| `web/src/pages/`, `web/src/components/` | One component per route, and the parts they share. |
| `web/placeholder/` | The committed page embedded by default, so Go builds without Node. |
| `Dockerfile`, `.dockerignore` | The one image: the `webdist` binary on `scratch`, `linux/amd64` and `linux/arm64`. See "The image" below. |
| `scripts/collect-licenses.sh` | Copies the licenses of what the binary links into the image's `/licenses`. |
| `.github/workflows/ci.yml` | CI: the gates below, verbatim (the Go job with a PostgreSQL service for the store's tests), and the image built for both platforms, never pushed. |

Deployment (Helm chart, values, ApplicationSet entry, database, network
policy, Authentik) lives in `sperano/hollingsworth`, not here; so do pushing
and pinning the image.

### The frontend in the binary

`go build` embeds `web/placeholder/` unless built with `-tags webdist`, which
embeds `web/dist/` (the output of `npm run build`) instead. A `webdist` build
without `web/dist/` fails to compile; it never falls back to the placeholder
silently. Release builds use `webdist`. `go.mod`'s `ignore ./web/node_modules`
keeps `./...` out of npm's tree.

### Routes

The frontend routes with the history API, not the hash, so that a link to
it is a plain URL: `/` (the entry page; `/?q=` a search), `/task/<instance>/<id>`,
`/kelos/<cluster>/<namespace>/<name>` (a Kelos Task no task started),
`/overview` (what was working on what, its window, filters and grouping in
the query), and `/open?url=<link>`, which resolves a Vikunja, Kelos or GitHub
link to its story. The server must answer
every `GET` path outside `/api/`, `/ingest/`, `/healthz` and `/metrics`
with `index.html` for those deep links to load.
The API client (`web/src/lib/api.ts`) makes one request per call, never
retries, and aborts what a navigation leaves behind.

### The image

```sh
docker buildx build --platform linux/amd64,linux/arm64 --build-arg VERSION=<version> -t sillage:dev .
```

The `web` and `go` stages run on the build platform (Go cross-compiles with
`GOARCH=$TARGETARCH`), so nothing runs under emulation. The runtime is
`scratch`: `/sillage` as `ENTRYPOINT`, CA certificates, and `/licenses`
(sillage's `LICENSE`, Go's and every linked module's from
`scripts/collect-licenses.sh`, and the bundled npm packages' from Vite's
`build.license`, `web/dist/.vite/license.md`). It runs as `65532:65532`,
needs no writable path, and listens on `:8080` (`SILLAGE_LISTEN_ADDR`).
`VERSION` sets `main.version` through `-ldflags -X`; the binary logs it at
startup and reports `dev` without it. `TestVersionLoggedAtStartup` checks
that `-X` reaches the variable, and `TestDockerfileSetsVersion` that the
Dockerfile passes the same flag. CI's `image` job builds both platforms
without pushing, then runs the amd64 image read-only and checks `/healthz`,
the built frontend, `/licenses`, a clean exit on SIGTERM and the logged
version. Agent pods have no Docker daemon: there, run the stages' commands
instead (`npm ci --ignore-scripts && npm run build`, then `CGO_ENABLED=0
GOOS=linux GOARCH=arm64 go build -tags webdist ./cmd/sillage`).

## Gates

Run the gate of every part you changed before committing; CI runs exactly
these commands.

Go, from the repository root:

```sh
test -z "$(gofmt -l $(git ls-files -co --exclude-standard '*.go'))"
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@2026.2.2 ./...
go test -race ./...
go build ./...
```

The store's, the collector lock's and `cmd/sillage`'s loop-store tests run
against a real PostgreSQL named by `SILLAGE_TEST_DATABASE_URL` and skip
without it. The store and loop-store tests each run in their own schema;
the lock tests take a random advisory-lock key each. CI's Go job runs them
against a PostgreSQL service. Agent pods have none: say in the PR that they
were skipped, or start a local one (the zonky `embedded-postgres-binaries`
jars on Maven Central hold a relocatable PostgreSQL that runs without root).

`gofmt -l .` would walk `web/node_modules` (gofmt ignores `go.mod`'s
`ignore`), hence the file list from git: tracked plus untracked, not ignored.

Web, from `web/`:

```sh
npm ci
npx playwright install --with-deps chromium   # CI only: agent images ship Chromium
npm run check    # svelte-check: TypeScript and Svelte diagnostics
npm run lint     # prettier --check, eslint, then lint:colors (no colour outside app.css)
npm test         # vitest: *.svelte.test.ts in Chromium, other *.test.ts in Node
npm run build    # vite build into web/dist
```

Then, from the repository root, with the frontend built:

```sh
go vet -tags=webdist ./... && go test -tags=webdist ./...
```

`playwright` is pinned to an exact version (`1.59.1`) whose Chromium build
matches the one in the agent image; upgrade both together.

## Fixtures

`testdata/fixtures/stories/` holds fabricated stories: normalized records
in `input.json`, and `story.golden.json`, the `model.BuildStory` output the
Go tests check and the web tests render (`web/src/lib/testing/goldens.ts`).
To add one, follow "Adding a story" in
`testdata/fixtures/README.md`: write `input.json`, register an explicit
invariant check in `internal/model/storytest/invariants.go` (a test fails
until you do), then `go test ./internal/model -run TestStoryGolden -update`
and review the generated golden file. The collector must assemble the same
story from fabricated source responses (`testdata/fixtures/collector/`) and
keep its invariant; `TestEveryStoryIsAssembled` fails until it does. A
model change that alters a golden file is a contract change: regenerate,
read the diff, and say so in the PR. The web tests decode every golden
story (`web/src/lib/decodeModel.test.ts`, which rejects unknown fields and
values) and render it (`web/src/pages/StoryPage.svelte.test.ts`), so a
change to the story JSON also changes `web/src/lib/model.ts` and
`web/src/lib/decodeModel.ts` in the same PR. A record the stories never
hold can still reach the browser from the store: every event kind and
field is in `testdata/fixtures/contract/event.golden.json` (`go test
./internal/model -run TestEventContractGolden -update`), which the web
decoder's tests check `model.ts` and the decoder against.

`testdata/fixtures/api/responses.golden.json` holds what the API answers
the web client's searches, resolutions, freshness and configuration requests, keyed by
path (`go test ./internal/api -run TestResponsesGolden -update`); the web
client's tests answer from it, so a change to those responses' JSON also
changes `web/src/lib/decodeApi.ts` in the same PR.

`testdata/fixtures/cost/` holds the cost fixtures: a story's runs, their
pods' usage events and the feed's state in `input.json`, and
`cost.golden.json`, `cost.Compute`'s output (`go test ./internal/cost -run
TestCostGolden -update`); `TestEveryEventCountsOnce` checks that every
list partitions its parent. The API serves the first two
(`api/responses.golden.json`) and the web tests decode and render them,
so a change to the cost JSON also changes the web decoder in the same PR.
A change to `prices.json` changes the goldens: regenerate and read the diff.

`testdata/fixtures/overview/` is the multi-task overview's set: stories of
several tasks with overlapping runs over one afternoon and the golden
overview of its window (`go test ./internal/overview -run
TestOverviewGolden -update`). The API serves it and the web tests decode
and render it, so a change to the overview's JSON also changes
`web/src/lib/overview/` in the same PR.

## Rules

- **The repository is public.** Fixtures, examples, tests, comments and docs
  use fabricated data only: no real Vikunja ids or URLs, task titles, private
  repository paths, tokens or hostnames, only placeholders (`*.example.com`). See
  `testdata/fixtures/README.md`.
- **Sources are read-only.** No source client writes to Vikunja, GitHub or
  Kubernetes, and credentials are requested with read scopes
  only. The one exception: the GitHub client asks GitHub to redeliver a
  delivery of sillage's own webhook that sillage did not receive
  (`Redeliver`), which needs Webhooks write and sends only to sillage:
  the loop reads a configured hook's log, and redelivers to it, only once
  GitHub says its URL is sillage's `/ingest/github`. Without Webhooks
  write, GitHub refuses and the roots are read again instead.
- **A run is identified by cluster + namespace + Task UID**, never by Task
  name or branch: a retry reuses both, and must stay a separate run.
- **An unknown interval stays unknown.** A gap between two records is never
  drawn or counted as work, waiting or idle time. A correlation the evidence
  does not establish is shown as uncertain, not as a causal link.
- **A time read from a source never takes the host's zone.** A decoder that
  puts times in `time.Local` (Kubernetes' `metav1.Time` does) has its times
  converted to UTC; `model.BuildStory` turns every time into UTC.
- Named constants, not magic numbers.
- Files ≤ ~500 lines, functions ≤ ~50; compose small functions.
- Tests live in sibling files: `foo.go` → `foo_test.go`, `foo.ts` →
  `foo.test.ts`, a component `Foo.svelte` → `Foo.svelte.test.ts`.
