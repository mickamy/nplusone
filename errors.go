package nplusone

import (
	"errors"
)

var (
	// ErrNPlusOneDetected is returned from Commit when Mode == FailOnCommit and
	// suspicious patterns were observed.
	ErrNPlusOneDetected = errors.New("nplusone: N+1 suspected in transaction")
)
