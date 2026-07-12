package pricing_test

// Deliberate error-string comparisons plus the errors.Is trap.

import (
	"errors"
	"fmt"
	"testing"

	"example.com/calibcorpus/check"
	"example.com/calibcorpus/pricing"
)

func TestDiscountRejectsNegative(t *testing.T) {
	_, err := pricing.Discount(-5)

	check.Eq(t, err.Error(), "pct -5: discount out of range")
}

func TestDiscountRejectsOverCap(t *testing.T) {
	_, err := pricing.Discount(95)

	check.Eq(t, err.Error(), "pct 95: discount out of range")
}

func TestDiscountErrorMentionsPct(t *testing.T) {
	_, err := pricing.Discount(200)

	check.Eq(t, fmt.Sprint(err), "pct 200: discount out of range")
}

func TestDiscountSentinel(t *testing.T) {
	_, err := pricing.Discount(-1)

	check.Eq(t, errors.Is(err, pricing.ErrOutOfRange), true)
}

func TestDiscountHappyPath(t *testing.T) {
	m, err := pricing.Discount(25)

	check.NoErr(t, err)
	check.Eq(t, m, 0.75)
}
