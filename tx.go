package nplusone

import (
	"database/sql/driver"
	"fmt"
	"log"
	"sync"
	"time"
)

// tx wraps driver.Tx and collects per-SQL-shape stats during the lifetime of
// the transaction.
type tx struct {
	base  driver.Tx
	owner *conn

	id   string
	mu   sync.Mutex
	stat map[string]*queryStat // normalized SQL -> stats
}

// queryStat (query statistics) tracks how many times a particular normalized
// SQL statement was executed and how many distinct argument sets were used.
// It serves as the core data structure for N+1 detection.
type queryStat struct {
	// count is the total number of times this SQL was executed in the transaction.
	count int

	// distinctArgs stores hashes of unique argument combinations observed for this SQL.
	distinctArgs map[string]struct{}
}

func newTx(base driver.Tx, owner *conn) *tx {
	return &tx{
		base:  base,
		owner: owner,
		id:    fmt.Sprintf("%d", time.Now().UnixNano()),
		stat:  make(map[string]*queryStat),
	}
}

// Commit evaluates the collected stats and either fails (FailOnCommit) or
// proceeds after notifying (WarnOnly/CollectOnly).
func (t *tx) Commit() error {
	det := t.detect()
	if len(det.Findings) > 0 {
		if cb := t.owner.cfg.OnDetect; cb != nil {
			cb(det)
		}
		switch t.owner.cfg.Mode {
		case FailOnCommit:
			t.owner.clearTx(t)
			return ErrNPlusOneDetected

		case WarnOnly:
			log.Printf("[nplusone] N+1 suspected in tx %s: %d findings", t.id, len(det.Findings))
		case CollectOnly:
			// no-op
		}
	}
	err := t.base.Commit()
	t.owner.clearTx(t)
	return err
}

// Rollback forwards then clears the active transaction on the owning conn.
func (t *tx) Rollback() error {
	err := t.base.Rollback()
	t.owner.clearTx(t)
	return err
}

// record is called by conn/stmt whenever a statement executes while this
// transaction is active.
func (t *tx) record(rawSQL string, args []any) {
	norm := normalizeSQL(rawSQL)
	fp := argsFingerprint(args)

	t.mu.Lock()
	st := t.stat[norm]
	if st == nil {
		st = &queryStat{distinctArgs: make(map[string]struct{})}
		t.stat[norm] = st
	}
	st.count++
	st.distinctArgs[fp] = struct{}{}
	t.mu.Unlock()
}

// detect converts the accumulated stats into a Detection value according to
// the current thresholds.
func (t *tx) detect() Detection {
	t.mu.Lock()
	defer t.mu.Unlock()

	d := Detection{TxID: t.id}
	for sql, st := range t.stat {
		if st.count >= t.owner.cfg.NPlus1Threshold && len(st.distinctArgs) >= t.owner.cfg.MinDistinctArgs {
			d.Findings = append(d.Findings, Finding{
				NormalizedSQL: sql,
				Count:         st.count,
				DistinctArgs:  len(st.distinctArgs),
			})
		}
	}
	return d
}
