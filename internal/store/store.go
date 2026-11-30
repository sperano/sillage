package store

import (
	"context"
	"errors"
	"fmt"
	"net"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sperano/sillage/internal/model"
)

// saveLockID is the transaction advisory lock every write takes, so that
// the rules that read before they write (re-keying and observation ranges)
// see one save at a time.
const (
	saveLockID int64 = 0x5111a6e0002

	postgresCannotConnectNowCode   = "57P03"
	postgresTooManyConnectionsCode = "53300"
)

// ErrNotFound is returned for a root the store has no story of.
var ErrNotFound = errors.New("store: not found")

// ErrConnecting marks a failure to establish the store's initial database
// connection. Callers may retry it; other Open errors are not transient.
var ErrConnecting = errors.New("store: connecting")

// Reader is what the read API needs from the store.
type Reader interface {
	// Story returns everything stored about root, as model.BuildStory
	// assembles it, or ErrNotFound.
	Story(ctx context.Context, root model.Root) (model.Story, error)
	// SearchRoots lists the stored roots that match q, most recently
	// active first.
	SearchRoots(ctx context.Context, q RootQuery) ([]RootSummary, error)
	// Coverage returns how far each source was read for root, or
	// ErrNotFound.
	Coverage(ctx context.Context, root model.Root) ([]model.Coverage, error)
	// Root returns a stored root's summary, or ErrNotFound.
	Root(ctx context.Context, root model.Root) (RootSummary, error)
	// RootsOfPullRequest returns the roots whose stories hold the pull
	// request.
	RootsOfPullRequest(ctx context.Context, key model.PRKey) ([]RootSummary, error)
	// RootsOfRuns returns the roots whose stories hold a run q names, in
	// any cluster.
	RootsOfRuns(ctx context.Context, q RunQuery) ([]RootSummary, error)
	// Freshness returns how recently each source instance was read,
	// across the stored roots.
	Freshness(ctx context.Context) ([]SourceFreshness, error)
	// Deliveries returns the latest limit webhook delivery attempts that
	// named root, oldest first, each with root's next read from its
	// source, or ErrNotFound.
	Deliveries(ctx context.Context, root model.Root, limit int) ([]model.RootDelivery, error)
	// Activity returns the roots that may have been active in a window,
	// with the records an overview reads of them, or ErrTooManyRoots.
	Activity(ctx context.Context, q ActivityQuery) ([]RootActivity, error)
	// UsageOf returns the usage events of story's runs, every pod each of
	// its runs keyed by Task UID was seen with, and how far the usage feed
	// has read.
	UsageOf(ctx context.Context, story model.Story) (StoryUsage, error)
}

var _ Reader = (*Store)(nil)

// Store persists model records in PostgreSQL.
type Store struct {
	pool      *pgxpool.Pool
	retention Retention
}

// Open connects to the database, applies the embedded migrations it lacks
// and returns the store. Its errors never quote the connection string.
func Open(ctx context.Context, cfg Config) (*Store, error) {
	pc, err := cfg.poolConfig()
	if err != nil {
		return nil, err
	}
	return open(ctx, pc, cfg.Retention)
}

func open(ctx context.Context, pc *pgxpool.Config, retention Retention) (*Store, error) {
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		if isTransientConnectError(err) {
			return nil, fmt.Errorf("%w: %w", ErrConnecting, err)
		}
		return nil, fmt.Errorf("store: connecting: %w", err)
	}
	if err := migrate(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool, retention: retention}, nil
}

func isTransientConnectError(err error) bool {
	var serverError *pgconn.PgError
	if errors.As(err, &serverError) {
		return serverError.Code == postgresCannotConnectNowCode ||
			serverError.Code == postgresTooManyConnectionsCode
	}
	var networkError net.Error
	return errors.As(err, &networkError) || pgconn.SafeToRetry(err)
}

// Close closes the connections.
func (s *Store) Close() { s.pool.Close() }

// write runs fn in a transaction holding the save lock.
func (s *Store) write(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", saveLockID); err != nil {
			return err
		}
		return fn(tx)
	})
}

// rootID returns the id of a stored root, or ErrNotFound.
func rootID(ctx context.Context, tx pgx.Tx, root model.Root) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, "SELECT id FROM roots WHERE ref = $1", rootRef(root).String()).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}

// rootRef is the reference of a valid root's key: a task's, or a Kelos
// Task's.
func rootRef(root model.Root) model.Ref {
	return root.Ref()
}
