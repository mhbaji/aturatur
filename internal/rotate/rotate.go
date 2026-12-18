// Package rotate decides which old backup files to delete.
package rotate

import "sort"

// Oldest returns the names to delete so that only the newest `keep` remain.
// Names are compared as strings, so date-stamped names (app-20261218.db) sort
// oldest first. The input slice is not modified.
func Oldest(names []string, keep int) []string {
	if keep < 0 {
		keep = 0
	}
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	if len(sorted) <= keep {
		return nil
	}
	return sorted[:len(sorted)-keep]
}
