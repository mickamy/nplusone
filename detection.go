package nplusone

// Detection represents the complete report for a single transaction.
// It is passed to the Config.OnDetect callback.
type Detection struct {
	// TxID is a unique identifier for this transaction within the process.
	TxID string

	// Findings is a slice of all query patterns considered suspicious.
	Findings []Finding
}

// Finding describes one normalized SQL that tripped the N+1 heuristic.
type Finding struct {
	// NormalizedSQL is the SQL after literal normalization and whitespace collapse.
	NormalizedSQL string

	// Count is how many times this SQL shape was executed in the transaction.
	Count int

	// DistinctArgs is how many unique argument sets were observed.
	DistinctArgs int
}
