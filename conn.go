package nplusone

import (
	"context"
	"database/sql/driver"
	"sync"
)

// conn wraps a physical driver.Conn and tracks the current transaction (at most
// one per physical connection in database/sql). When a Tx is active, query
// executions are recorded via recordIfInTx.
type conn struct {
	base driver.Conn
	cfg  Config

	mu     sync.Mutex
	active *tx // non-nil while a transaction opened on this conn is active
}

func newConn(base driver.Conn, cfg Config) *conn { return &conn{base: base, cfg: cfg} }

func (c *conn) Prepare(query string) (driver.Stmt, error) {
	st, err := c.base.Prepare(query)
	if err != nil {
		return nil, err
	}
	return &stmt{base: st, owner: c, rawQuery: query}, nil
}

func (c *conn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	if p, ok := c.base.(driver.ConnPrepareContext); ok {
		st, err := p.PrepareContext(ctx, query)
		if err != nil {
			return nil, err
		}
		return &stmt{base: st, owner: c, rawQuery: query}, nil
	}
	return c.Prepare(query)
}

func (c *conn) Begin() (driver.Tx, error) {
	tx, err := c.base.Begin()
	if err != nil {
		return nil, err
	}
	return c.wrapTx(tx), nil
}

func (c *conn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if b, ok := c.base.(driver.ConnBeginTx); ok {
		tx, err := b.BeginTx(ctx, opts)
		if err != nil {
			return nil, err
		}
		return c.wrapTx(tx), nil
	}
	return c.Begin()
}

func (c *conn) wrapTx(base driver.Tx) driver.Tx {
	t := newTx(base, c)
	c.mu.Lock()
	c.active = t
	c.mu.Unlock()
	return t
}

func (c *conn) clearTx(t *tx) {
	c.mu.Lock()
	if c.active == t {
		c.active = nil
	}
	c.mu.Unlock()
}

func (c *conn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if e, ok := c.base.(driver.ExecerContext); ok {
		c.recordIfInTx(query, extractValues(args))
		return e.ExecContext(ctx, query, args)
	}
	return nil, driver.ErrSkip
}

func (c *conn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if q, ok := c.base.(driver.QueryerContext); ok {
		c.recordIfInTx(query, extractValues(args))
		return q.QueryContext(ctx, query, args)
	}
	return nil, driver.ErrSkip
}

func (c *conn) recordIfInTx(rawSQL string, args []any) {
	c.mu.Lock()
	t := c.active
	c.mu.Unlock()
	if t != nil {
		t.record(rawSQL, args)
	}
}

func (c *conn) Ping(ctx context.Context) error {
	if p, ok := c.base.(driver.Pinger); ok {
		return p.Ping(ctx)
	}
	return nil
}

func (c *conn) CheckNamedValue(nv *driver.NamedValue) error {
	if ck, ok := c.base.(driver.NamedValueChecker); ok {
		return ck.CheckNamedValue(nv)
	}
	return nil
}

func (c *conn) ResetSession(ctx context.Context) error {
	if r, ok := c.base.(driver.SessionResetter); ok {
		return r.ResetSession(ctx)
	}
	return nil
}

func (c *conn) Close() error {
	return c.base.Close()
}

func extractValues(vals []driver.NamedValue) []any {
	res := make([]any, len(vals))
	for i, v := range vals {
		res[i] = v.Value
	}
	return res
}
