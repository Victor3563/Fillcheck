package config

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Victor3563/Fillcheck/internal/market"
)

const (
	nsDigits      = 9
	moneyDigits   = 4
	secondsPerMin = 60
	minutesPerH   = 60
	hoursPerDay   = 24
	nsPerSecond   = 1_000_000_000
)

var (
	ErrClock   = errors.New("clock time must be HH:MM:SS[.fraction] within a day")
	ErrDollars = errors.New("amount must be dollars with at most 4 decimals")
)

// ParseClock converts "HH:MM:SS[.fraction]" to nanoseconds since midnight; "24:00:00" is the end of the day.
func ParseClock(s string) (market.Timestamp, error) {
	hms, frac, _ := strings.Cut(s, ".")
	seconds, okClock := clockSeconds(hms)
	ns, errFrac := fraction(frac, nsDigits)
	if !okClock || errFrac != nil {
		return 0, fmt.Errorf("%w: %q", ErrClock, s)
	}
	total := market.Timestamp(seconds)*nsPerSecond + market.Timestamp(ns)
	if total > hoursPerDay*minutesPerH*secondsPerMin*nsPerSecond {
		return 0, fmt.Errorf("%w: %q", ErrClock, s)
	}
	return total, nil
}

func clockSeconds(hms string) (int, bool) {
	parts := strings.Split(hms, ":")
	if len(parts) != 3 {
		return 0, false
	}
	h, okH := boundedInt(parts[0], hoursPerDay)
	m, okM := boundedInt(parts[1], minutesPerH-1)
	sec, okS := boundedInt(parts[2], secondsPerMin-1)
	return (h*minutesPerH+m)*secondsPerMin + sec, okH && okM && okS
}

func boundedInt(s string, maxValue int) (int, bool) {
	v, err := strconv.Atoi(s)
	return v, err == nil && v >= 0 && v <= maxValue && !strings.HasPrefix(s, "+")
}

// FormatClock is the inverse of ParseClock with the shortest exact fraction.
func FormatClock(t market.Timestamp) string {
	sec := int64(t) / nsPerSecond
	ns := int64(t) % nsPerSecond
	clock := fmt.Sprintf("%02d:%02d:%02d", sec/3600, sec%3600/secondsPerMin, sec%secondsPerMin)
	if ns == 0 {
		return clock
	}
	return clock + "." + strings.TrimRight(fmt.Sprintf("%09d", ns), "0")
}

func parseOptionalClock(s string) (market.Timestamp, error) {
	if s == "" {
		return 0, nil
	}
	return ParseClock(s)
}

// ParseDollars converts a non-negative dollar amount like "0.0035" to exact money units.
func ParseDollars(s string) (market.Money, error) {
	whole, frac, _ := strings.Cut(strings.TrimSpace(s), ".")
	dollars, err := strconv.ParseInt(whole, 10, 32)
	if err != nil || dollars < 0 || strings.HasPrefix(whole, "-") {
		return 0, fmt.Errorf("%w: %q", ErrDollars, s)
	}
	units, err := fraction(frac, moneyDigits)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", ErrDollars, s)
	}
	return market.Money(dollars)*market.UnitsPerDollar + market.Money(units), nil
}

func fraction(digits string, width int) (int64, error) {
	if digits == "" {
		return 0, nil
	}
	if len(digits) > width || strings.ContainsAny(digits, "+-") {
		return 0, strconv.ErrSyntax
	}
	return strconv.ParseInt(digits+strings.Repeat("0", width-len(digits)), 10, 64)
}

// Window resolves the period against the first and last event times of the data.
func (p Period) Window(first, last market.Timestamp) (start, end market.Timestamp, err error) {
	start, end = first, last
	if p.Start != "" {
		if start, err = ParseClock(p.Start); err != nil {
			return 0, 0, err
		}
	}
	if p.End != "" {
		if end, err = ParseClock(p.End); err != nil {
			return 0, 0, err
		}
	}
	return start, end, nil
}

func (c Costs) Fee() (market.Money, error) {
	return ParseDollars(c.FeePerShare)
}
