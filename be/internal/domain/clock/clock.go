// Package clock is the port use cases read the time through, so tests can set it.
package clock

import "time"

// Clock tells the current time. A use case reads it once per call and uses that value throughout.
type Clock interface {
	Now() time.Time
}
