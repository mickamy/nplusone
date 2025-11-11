package nplusone

import (
	"context"
	"database/sql/driver"
)

// stmt wraps a prepared statement and forwards calls while tapping into the
// owner's recordIfInTx hook to accumulate statistics per active Tx.
type stmt struct {
	base     driver.Stmt
	owner    *conn
	rawQuery string
}

func (s *stmt) Close() error { return s.base.Close() }

func (s *stmt) NumInput() int { return s.base.NumInput() }

// Exec (legacy) path with []driver.Value.
func (s *stmt) Exec(args []driver.Value) (driver.Result, error) {
	s.owner.recordIfInTx(s.rawQuery, valuesToAny(args))
	return s.base.Exec(args)
}

// Query (legacy) path with []driver.Value.
func (s *stmt) Query(args []driver.Value) (driver.Rows, error) {
	s.owner.recordIfInTx(s.rawQuery, valuesToAny(args))
	return s.base.Query(args)
}

// ExecContext uses the base statement's context-aware path when available,
// falling back to the legacy Exec signature.
func (s *stmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	s.owner.recordIfInTx(s.rawQuery, extractValues(args))
	if e, ok := s.base.(driver.StmtExecContext); ok {
		return e.ExecContext(ctx, args)
	}
	return s.base.Exec(namedToLegacy(args))
}

// QueryContext uses the base statement's context-aware path when available,
// falling back to the legacy Query signature.
func (s *stmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	s.owner.recordIfInTx(s.rawQuery, extractValues(args))
	if q, ok := s.base.(driver.StmtQueryContext); ok {
		return q.QueryContext(ctx, args)
	}
	return s.base.Query(namedToLegacy(args))
}

// valuesToAny converts []driver.Value to []any for uniform recording.
func valuesToAny(vals []driver.Value) []any {
	out := make([]any, len(vals))
	for i := range vals {
		out[i] = vals[i]
	}
	return out
}

// namedToLegacy converts []driver.NamedValue to the legacy []driver.Value form.
func namedToLegacy(vals []driver.NamedValue) []driver.Value {
	out := make([]driver.Value, len(vals))
	for i := range vals {
		out[i] = vals[i].Value
	}
	return out
}
