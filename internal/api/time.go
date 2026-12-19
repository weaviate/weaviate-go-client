package api

import "time"

// TimeLayout preserves fractional seconds in properties and filter values.
const TimeLayout = time.RFC3339Nano

// timeFromString parses a timestamp formatted in [TimeLayout].
func timeFromString(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(TimeLayout, s)
	if err != nil {
		return time.Time{}, err
	}
	return t, nil
}

// timeFromUnix parses a UNIX timestamp, which, in the Weaviate server,
// uses a millisecond precision.
func timeFromUnix(ts int64) time.Time {
	return time.UnixMilli(ts)
}

// durationFromSeconds converts seconds to [time.Duration]
// preserving the fractional amount (ms / μs / ns).
func durationFromSeconds(seconds float32) time.Duration {
	return time.Duration(float64(seconds) * float64(time.Second))
}
