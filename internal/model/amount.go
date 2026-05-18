package model

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Amount stores currency in minor units (pence) to avoid floating-point
// rounding errors when applying deposits, withdrawals, and balance limits.
type Amount int64

const MaxBalance Amount = 1000000
const MaxTransactionAmount Amount = 1000000

func NewAmountFromFloat(f float64) Amount {
	return Amount(math.Round(f * 100))
}

func (a Amount) IsPositive() bool {
	return a > 0
}

func (a Amount) MarshalJSON() ([]byte, error) {
	v := int64(a)
	sign := ""
	if v < 0 {
		sign = "-"
		v = -v
	}
	major := v / 100
	minor := v % 100
	return []byte(fmt.Sprintf("%s%d.%02d", sign, major, minor)), nil
}

// UnmarshalJSON parses a JSON number directly from its source text instead of
// going through float64, preserving exact penny precision and rejecting values
// with more than two decimal places.
func (a *Amount) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		return fmt.Errorf("invalid amount")
	}

	negative := false
	if strings.HasPrefix(s, "-") {
		negative = true
		s = strings.TrimPrefix(s, "-")
	}

	parts := strings.Split(s, ".")
	if len(parts) > 2 || parts[0] == "" {
		return fmt.Errorf("invalid amount")
	}

	for _, r := range parts[0] {
		if r < '0' || r > '9' {
			return fmt.Errorf("invalid amount")
		}
	}

	major, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid amount: %w", err)
	}

	var minor int64
	if len(parts) == 2 {
		if parts[1] == "" || len(parts[1]) > 2 {
			return fmt.Errorf("amount must have at most two decimal places")
		}
		for _, r := range parts[1] {
			if r < '0' || r > '9' {
				return fmt.Errorf("invalid amount")
			}
		}

		fraction := parts[1]
		if len(fraction) == 1 {
			fraction += "0"
		}
		minor, err = strconv.ParseInt(fraction, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid amount: %w", err)
		}
	}

	if major > (math.MaxInt64-minor)/100 {
		return fmt.Errorf("amount is too large")
	}

	total := major*100 + minor
	if negative {
		total = -total
	}
	*a = Amount(total)
	return nil
}
