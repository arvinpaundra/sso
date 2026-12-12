package identity

import (
	"slices"
	"time"
)

// LockedUntil returns the time when password sign-in for an email unlocks, given the times of its
// Sign-in Failures. Five failures within one LockoutWindow lock the email until one LockoutWindow
// after the fifth of them. The zero time means no lock.
func LockedUntil(failures []time.Time) time.Time {
	sorted := slices.Clone(failures)
	slices.SortFunc(sorted, time.Time.Compare)

	var until time.Time

	for fifth := MaxSignInFailures - 1; fifth < len(sorted); fifth++ {
		first := fifth - (MaxSignInFailures - 1)
		if sorted[fifth].Sub(sorted[first]) > LockoutWindow {
			continue
		}

		candidate := sorted[fifth].Add(LockoutWindow)
		if candidate.After(until) {
			until = candidate
		}
	}

	return until
}
