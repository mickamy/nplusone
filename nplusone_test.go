package nplusone_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/mickamy/nplusone"
)

type fakeDriver struct{}

func (fakeDriver) Open(name string) (driver.Conn, error)               { return &fakeConn{}, nil }
func (fakeDriver) OpenConnector(name string) (driver.Connector, error) { return &fakeConnector{}, nil }

type fakeConnector struct{}

func (c *fakeConnector) Connect(ctx context.Context) (driver.Conn, error) { return &fakeConn{}, nil }
func (c *fakeConnector) Driver() driver.Driver                            { return fakeDriver{} }

type fakeConn struct{}

func (c *fakeConn) Begin() (driver.Tx, error) { return &fakeTx{}, nil }
func (c *fakeConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return &fakeTx{}, nil
}

func (c *fakeConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	return driver.RowsAffected(1), nil
}

func (c *fakeConn) Prepare(query string) (driver.Stmt, error) { return &fakeStmt{}, nil }
func (c *fakeConn) Close() error                              { return nil }
func (c *fakeConn) Ping(context.Context) error                { return nil }

type fakeStmt struct{}

func (s *fakeStmt) Close() error  { return nil }
func (s *fakeStmt) NumInput() int { return -1 }
func (s *fakeStmt) Exec(args []driver.Value) (driver.Result, error) {
	return driver.RowsAffected(1), nil
}
func (s *fakeStmt) Query(args []driver.Value) (driver.Rows, error) { return nil, errors.New("unused") }

type fakeTx struct{ committed atomic.Bool }

func (t *fakeTx) Commit() error   { t.committed.Store(true); return nil }
func (t *fakeTx) Rollback() error { return nil }

func openTestDB(t *testing.T, cfg nplusone.Config) *sql.DB {
	t.Helper()
	base := fakeDriver{}
	baseConn, err := base.OpenConnector("")
	if err != nil {
		t.Fatalf("OpenConnector: %v", err)
	}
	wrapped := nplusone.WrapConnector(baseConn, cfg)
	return sql.OpenDB(wrapped)
}

func execN(t *testing.T, tx *sql.Tx, query string, argSets ...[]any) {
	t.Helper()
	for _, args := range argSets {
		// Convert []any -> []driver.NamedValue via database/sql; the sql package
		// handles this when using ExecContext with variadic arguments.
		if _, err := tx.ExecContext(t.Context(), query, args...); err != nil {
			t.Fatalf("ExecContext failed: %v", err)
		}
	}
}

const query = "SELECT * FROM comments WHERE post_id = ?"

func TestFailOnCommit_DetectsAndFails(t *testing.T) {
	var got nplusone.Detection
	cfg := nplusone.Config{
		NPlus1Threshold: 3,
		MinDistinctArgs: 2,
		Mode:            nplusone.FailOnCommit,
		OnDetect:        func(d nplusone.Detection) { got = d },
	}
	db := openTestDB(t, cfg)
	t.Cleanup(func() { _ = db.Close() })

	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}

	// Same query shape, args vary across calls → triggers N+1 (count=3, distinct=2)
	execN(t, tx, query, []any{1}, []any{2}, []any{1})

	err = tx.Commit()
	if !errors.Is(err, nplusone.ErrNPlusOneDetected) {
		t.Fatalf("expected ErrNPlusOneDetected, got %v", err)
	}
	if got.TxID == "" || len(got.Findings) != 1 {
		t.Fatalf("unexpected detection: %+v", got)
	}
	f := got.Findings[0]
	if f.Count != 3 || f.DistinctArgs != 2 {
		t.Fatalf("unexpected finding stats: %+v", f)
	}
}

func TestWarnOnly_DetectsAndCommits(t *testing.T) {
	var called bool
	cfg := nplusone.Config{
		NPlus1Threshold: 2,
		MinDistinctArgs: 2,
		Mode:            nplusone.WarnOnly,
		OnDetect:        func(d nplusone.Detection) { called = true },
	}
	db := openTestDB(t, cfg)
	t.Cleanup(func() { _ = db.Close() })

	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	execN(t, tx, query, []any{10}, []any{11})

	if err := tx.Commit(); err != nil {
		t.Fatalf("commit should succeed in WarnOnly, got %v", err)
	}
	if !called {
		t.Fatalf("OnDetect should be called in WarnOnly mode")
	}
}

func TestCollectOnly_SilentAndCommits(t *testing.T) {
	var called bool
	cfg := nplusone.Config{
		NPlus1Threshold: 2,
		MinDistinctArgs: 2,
		Mode:            nplusone.CollectOnly,
		OnDetect:        func(d nplusone.Detection) { called = true },
	}
	db := openTestDB(t, cfg)
	t.Cleanup(func() { _ = db.Close() })

	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	execN(t, tx, query, []any{7}, []any{9})

	if err := tx.Commit(); err != nil {
		t.Fatalf("commit should succeed in CollectOnly, got %v", err)
	}
	// Our current implementation still calls OnDetect in CollectOnly.
	if !called {
		t.Fatalf("OnDetect should be called even in CollectOnly mode")
	}
}
