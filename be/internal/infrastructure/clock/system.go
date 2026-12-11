// Package clock provides the real Clock.
package clock

import "time"

// System is the wall clock.
type System struct{}

func (System) Now() time.Time {
	return time.Now()
}
