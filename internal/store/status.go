package store

import "time"

// Work status shown on cards and checklist items and counted on the dashboard.
const (
	StatusNotStarted = "not_started"
	StatusInProgress = "in_progress"
	StatusDone       = "done"
	StatusOnHold     = "on_hold"
)

// Today returns the local calendar date as YYYY-MM-DD. Tests replace it.
var Today = func() string { return time.Now().Format(dateLayout) }

const dateLayout = "2006-01-02"

// validDate reports whether s is a real calendar date in YYYY-MM-DD form.
func validDate(s string) bool {
	_, err := time.Parse(dateLayout, s)
	return err == nil
}

// checkDates validates a start/due pair (either may be nil): both must be real
// dates and start must not be after due.
func checkDates(start, due *string) error {
	if start != nil && !validDate(*start) {
		return ErrInvalidDate
	}
	if due != nil && !validDate(*due) {
		return ErrInvalidDate
	}
	if start != nil && due != nil && *start > *due { // ISO dates sort as text
		return ErrInvalidDateRange
	}
	return nil
}

// applyDate returns the value a date column will have after a patch field.
func applyDate(current *string, p OptionalString) *string {
	if p.Set {
		return p.Value
	}
	return current
}

// statusOf derives the status. Done wins over on-hold; otherwise the work has
// started once its start date is today or earlier.
func statusOf(done, onHold bool, start *string, today string) string {
	switch {
	case done:
		return StatusDone
	case onHold:
		return StatusOnHold
	case start != nil && *start != "" && *start <= today:
		return StatusInProgress
	default:
		return StatusNotStarted
	}
}
