// Package pricing computes discounts; its errors carry stable sentinels so
// callers can test with errors.Is instead of message text.
package pricing

import (
	"errors"
	"fmt"
)

var ErrOutOfRange = errors.New("discount out of range")

// Discount validates pct and returns the multiplier to apply.
func Discount(pct int) (float64, error) {
	if pct < 0 || pct > 90 {
		return 0, fmt.Errorf("pct %d: %w", pct, ErrOutOfRange)
	}
	return 1 - float64(pct)/100, nil
}
