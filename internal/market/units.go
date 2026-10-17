package market

import (
	"errors"
	"fmt"
	"math"
	"math/bits"
)

// Price is in LOBSTER units: one unit is $0.0001.
type Price int64

// Qty is a number of shares.
type Qty int64

// Money uses the same unit as Price: one unit is $0.0001.
type Money int64

// Timestamp is nanoseconds since midnight of the trading day.
type Timestamp int64

const (
	// Tick is the minimum price increment of US equities, $0.01.
	Tick Price = 100
	// UnitsPerDollar converts Price and Money to dollars.
	UnitsPerDollar = 10_000
	// MaxPrice is the highest price an order may carry; it keeps Price × Qty far from overflow.
	MaxPrice Price = 1_000_000_000
)

var ErrOverflow = errors.New("int64 overflow")

func Notional(p Price, q Qty) (Money, error) {
	hi, lo := bits.Mul64(abs64(int64(p)), abs64(int64(q)))
	if hi != 0 || lo > math.MaxInt64 {
		return 0, fmt.Errorf("notional %d × %d: %w", p, q, ErrOverflow)
	}
	m := Money(lo)
	if (p < 0) != (q < 0) {
		m = -m
	}
	return m, nil
}

func AddMoney(a, b Money) (Money, error) {
	sum := a + b
	if (b > 0 && sum < a) || (b < 0 && sum > a) {
		return 0, fmt.Errorf("add %d + %d: %w", a, b, ErrOverflow)
	}
	return sum, nil
}

func abs64(v int64) uint64 {
	if v < 0 {
		return uint64(-v)
	}
	return uint64(v)
}

func (t Timestamp) String() string {
	const (
		nsPerSecond = int64(1_000_000_000)
		secPerHour  = 3600
		secPerMin   = 60
	)
	sec := int64(t) / nsPerSecond
	ns := int64(t) % nsPerSecond
	return fmt.Sprintf("%02d:%02d:%02d.%09d", sec/secPerHour, sec%secPerHour/secPerMin, sec%secPerMin, ns)
}

// Dollars formats money exactly, with four decimals: "-12.3400".
func (m Money) Dollars() string {
	sign := ""
	if m < 0 {
		sign = "-"
	}
	units := abs64(int64(m))
	return fmt.Sprintf("%s%d.%04d", sign, units/UnitsPerDollar, units%UnitsPerDollar)
}
