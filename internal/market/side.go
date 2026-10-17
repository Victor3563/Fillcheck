package market

// Side is the side of an order. The zero value is invalid so that a forgotten field is caught.
type Side int8

const unknownName = "unknown"

const (
	SideUnknown Side = iota
	Buy
	Sell
)

func (s Side) String() string {
	switch s {
	case Buy:
		return "buy"
	case Sell:
		return "sell"
	default:
		return unknownName
	}
}

func (s Side) Opposite() Side {
	switch s {
	case Buy:
		return Sell
	case Sell:
		return Buy
	default:
		return SideUnknown
	}
}

func (s Side) IsValid() bool {
	return s == Buy || s == Sell
}

// Improves reports whether price a is strictly better than b for a resting order on side s:
// higher for bids, lower for asks.
func (s Side) Improves(a, b Price) bool {
	if s == Buy {
		return a > b
	}
	return a < b
}

// Reaches reports whether an order on side s with limit price limit would trade at price p.
func (s Side) Reaches(limit, p Price) bool {
	if s == Buy {
		return p <= limit
	}
	return p >= limit
}
