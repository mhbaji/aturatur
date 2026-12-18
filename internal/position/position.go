// Package position implements fractional indexing for ordered rows.
//
// Every card/list has a REAL "position". Moving an item only needs one new
// number placed between its two neighbours, so no other row is rewritten.
package position

const (
	// Step is the gap used when appending at an end of a list.
	Step = 1024.0
	// MinGap is the smallest gap allowed between two neighbours. Below this the
	// positions are renumbered (rebalanced) before inserting between them.
	MinGap = 1e-6
)

// Between returns a position strictly between prev and next.
// A nil bound means "no neighbour on that side".
func Between(prev, next *float64) float64 {
	switch {
	case prev == nil && next == nil:
		return Step
	case next == nil:
		return *prev + Step
	case prev == nil:
		return *next - Step
	default:
		return (*prev + *next) / 2
	}
}

// NeedsRebalance reports whether inserting between prev and next would leave
// too small a gap (so the whole sibling set should be renumbered first).
func NeedsRebalance(prev, next *float64) bool {
	return prev != nil && next != nil && *next-*prev < MinGap
}

// Renumber returns the evenly spaced positions Step, 2*Step, ... for n items.
func Renumber(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = float64(i+1) * Step
	}
	return out
}
