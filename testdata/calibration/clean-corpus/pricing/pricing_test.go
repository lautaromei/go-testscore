package pricing_test

// Pure unit tests using sentinel checks and value comparisons — no error-string
// comparisons, so fragility has no seeded trap. Small size, narrow scope.

import (
	"errors"
	"testing"

	"example.com/cleancorpus/check"
	"example.com/cleancorpus/pricing"
)

func TestDiscountHappyPath(t *testing.T) {
	m, err := pricing.Discount(25)

	check.NoErr(t, err)
	check.Eq(t, m, 0.75)
}

func TestDiscountZero(t *testing.T) {
	m, err := pricing.Discount(0)

	check.NoErr(t, err)
	check.Eq(t, m, 1.0)
}

func TestDiscountRejectsNegative(t *testing.T) {
	_, err := pricing.Discount(-5)

	check.Eq(t, errors.Is(err, pricing.ErrOutOfRange), true)
}

func TestDiscountRejectsOverCap(t *testing.T) {
	_, err := pricing.Discount(95)

	check.Eq(t, errors.Is(err, pricing.ErrOutOfRange), true)
}
