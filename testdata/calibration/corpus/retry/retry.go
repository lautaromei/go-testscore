// Package retry runs an operation until it succeeds, backing off in between.
package retry

import "time"

// Do retries op up to attempts times, sleeping backoff between tries.
func Do(attempts int, backoff time.Duration, op func() error) error {
	var err error
	for i := 0; i < attempts; i++ {
		if err = op(); err == nil {
			return nil
		}
		time.Sleep(backoff)
	}
	return err
}
