package nplusone

// DetectMode controls what happens when an N+1 pattern is detected at Commit.
// In development you typically use FailOnCommit. In production prefer WarnOnly
// or CollectOnly to avoid breaking requests.
type DetectMode int

const (
	// FailOnCommit returns an error from Tx.Commit when detection triggers.
	FailOnCommit DetectMode = iota
	// WarnOnly calls OnDetect but still commits successfully.
	WarnOnly
	// CollectOnly silently gathers stats; Commit proceeds with no notification.
	CollectOnly
)

// Config holds detector settings. All fields are optional; zero-values are
// replaced by defaults via applyDefaults.
type Config struct {
	// NPlus1Threshold is the minimal total count of a single normalized SQL
	// executed within one transaction to be considered suspicious.
	// Example: 5 (five identical query shapes in the same Tx)
	NPlus1Threshold int

	// MinDistinctArgs is the minimal number of distinct argument sets observed
	// for the same normalized SQL to trip detection. This helps distinguish
	// repeated retries/polling (same args) from true N+1 (different target IDs).
	// Example: 3 (three different primary key values)
	MinDistinctArgs int

	// Mode defines the action on detection.
	Mode DetectMode

	// OnDetect is invoked at Tx.Commit when findings exist. Use it to log,
	// emit metrics. It is not called when there are no findings.
	OnDetect func(Detection)
}

// applyDefaults fills zero-values with sensible defaults. Library-internal.
func (c *Config) applyDefaults() {
	if c.NPlus1Threshold <= 0 {
		c.NPlus1Threshold = 5
	}
	if c.MinDistinctArgs <= 0 {
		c.MinDistinctArgs = 3
	}
}
