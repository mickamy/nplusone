package nplusone

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// Notes:
//   - We DO NOT mask double-quoted identifiers (Postgres). Table/column names remain visible.
//   - We DO strip SQL comments to avoid noise and keyword collisions inside comments.
//   - We mask literals (single-quoted, E'..', dollar-quoted, numbers, hex/binary).
var (
	// -- line comments
	reLineComment = regexp.MustCompile(`--[^\n\r]*`)

	// /* block comments */
	reBlockComment = regexp.MustCompile(`/\*[\s\S]*?\*/`)

	// Dollar-quoted strings: $$...$$ or $tag$...$tag$
	// NOTE: Go's regexp (RE2) does NOT support backreferences (\1).
	// This pattern simply matches from the first $...$ to the next $...$ pair.
	reDollarQuoted = regexp.MustCompile(`(?s)\$[A-Za-z0-9_]*\$.*?\$[A-Za-z0-9_]*\$`)

	// E'...' (Postgres escape strings)
	reEscapedSingleQuotes = regexp.MustCompile(`E'(?:''|[^'])*'`)

	// Single-quoted string literals: 'foo', 'O''Reilly'
	reSingleQuotes = regexp.MustCompile(`'(?:''|[^'])*'`)

	// Postgres bind params: $1, $2, ...
	rePgParams = regexp.MustCompile(`\$\d+`)

	// Hex/binary string forms often seen in PG/MySQL:
	//   x'ABCD', X'ABCD', 0xDEADBEEF
	reHexLike = regexp.MustCompile(`(?i)\b0x[0-9A-F]+\b|(?i)\b[xx]'[0-9A-F]+'\b`)

	// Numeric literals: 123, 45.67, -8.9, 1e10 (conservative)
	reNumbers = regexp.MustCompile(`(?i)\b-?(?:\d+\.?\d*|\d*\.\d+)(?:e[+-]?\d+)?\b`)

	// Excess whitespace
	reSpaces = regexp.MustCompile(`\s+`)
)

// normalizeSQL converts a raw SQL string into a canonical form suitable for grouping.
// Heuristics:
//   - Strip comments
//   - Mask string/number/hex literals with '?'
//   - Keep double-quoted identifiers (Postgres) as-is
//   - Replace Postgres $n placeholders with '?' (optional; uncomment if needed)
//   - Collapse whitespace and trim
func normalizeSQL(q string) string {
	if q == "" {
		return q
	}
	out := q
	out = reLineComment.ReplaceAllString(out, "")
	out = reBlockComment.ReplaceAllString(out, "")
	out = strings.TrimSpace(out)
	out = reDollarQuoted.ReplaceAllString(out, "?")
	out = reEscapedSingleQuotes.ReplaceAllString(out, "?")
	out = reSingleQuotes.ReplaceAllString(out, "?")
	out = rePgParams.ReplaceAllString(out, "?")
	out = reHexLike.ReplaceAllString(out, "?")
	out = reNumbers.ReplaceAllString(out, "?")
	out = reSpaces.ReplaceAllString(out, " ")
	return strings.TrimSpace(out)
}

// argsFingerprint produces a stable hash for an argument slice.
func argsFingerprint(args []any) string {
	h := sha1.New()
	_, _ = io.WriteString(h, fmt.Sprintf("%#v", args))
	return hex.EncodeToString(h.Sum(nil))
}
