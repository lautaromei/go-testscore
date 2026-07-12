package retry_test

// Deliberate sleeps in tests plus the sleepless trap.

import (
	"errors"
	"testing"
	"time"

	"example.com/calibcorpus/check"
	"example.com/calibcorpus/retry"
)

func TestDoRetriesUntilSuccess(t *testing.T) {
	calls := 0
	err := retry.Do(3, time.Millisecond, func() error {
		calls++
		if calls < 2 {
			return errors.New("not yet")
		}
		return nil
	})
	time.Sleep(5 * time.Millisecond) // "settle" wait: the smell under test

	check.NoErr(t, err)
	check.Eq(t, calls, 2)
}

func TestDoGivesUpAfterAttempts(t *testing.T) {
	err := retry.Do(2, time.Millisecond, func() error { return errors.New("always") })
	time.Sleep(2 * time.Millisecond)

	check.Eq(t, err != nil, true)
}

func TestDoRunsConcurrently(t *testing.T) {
	done := make(chan error, 1)
	go func() { done <- retry.Do(1, 0, func() error { return nil }) }()
	time.Sleep(10 * time.Millisecond) // instead of reading the channel with a timeout

	check.NoErr(t, <-done)
}

func TestDoZeroAttempts(t *testing.T) {
	err := retry.Do(0, 0, func() error { return errors.New("never runs") })

	check.Eq(t, err == nil, true)
}
