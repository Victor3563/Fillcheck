package lobster

import (
	"fmt"
	"io"
	"strings"

	"github.com/Victor3563/Fillcheck/internal/market"
)

const (
	columnsPerLevel = 4
	emptyAskPrice   = 9_999_999_999
	emptyBidPrice   = -9_999_999_999
)

// ParseOrderbook reads an orderbook file. Row k is the book after event k of the message file.
// It returns the snapshots and the number of levels per side the file was recorded with.
func ParseOrderbook(r io.Reader) ([]market.Depth, int, error) {
	var (
		snapshots []market.Depth
		levels    int
	)
	err := eachLine(r, func(line string, _ int) error {
		depth, n, err := parseOrderbookLine(line)
		if err != nil {
			return err
		}
		if levels == 0 {
			levels = n
		}
		if n != levels {
			return fmt.Errorf("%w: %d levels, earlier rows have %d", ErrFormat, n, levels)
		}
		snapshots = append(snapshots, depth)
		return nil
	})
	if err != nil {
		return nil, 0, fmt.Errorf("orderbook file: %w", err)
	}
	return snapshots, levels, nil
}

func parseOrderbookLine(line string) (market.Depth, int, error) {
	fields := strings.Split(strings.TrimSpace(line), ",")
	if len(fields)%columnsPerLevel != 0 {
		return market.Depth{}, 0, fmt.Errorf("%w: %d columns is not a multiple of %d", ErrFormat, len(fields), columnsPerLevel)
	}
	values, err := parseInts(fields)
	if err != nil {
		return market.Depth{}, 0, err
	}
	levels := len(values) / columnsPerLevel
	var depth market.Depth
	for i := range levels {
		ask, bid, err := levelPair(values[i*columnsPerLevel : (i+1)*columnsPerLevel])
		if err != nil {
			return market.Depth{}, 0, fmt.Errorf("level %d: %w", i+1, err)
		}
		depth.Asks = appendLevel(depth.Asks, ask)
		depth.Bids = appendLevel(depth.Bids, bid)
	}
	return depth, levels, nil
}

func levelPair(v []int64) (ask, bid market.Level, err error) {
	ask = market.Level{Price: market.Price(v[0]), Qty: market.Qty(v[1])}
	bid = market.Level{Price: market.Price(v[2]), Qty: market.Qty(v[3])}
	if v[0] == emptyAskPrice {
		ask = market.Level{}
	}
	if v[2] == emptyBidPrice {
		bid = market.Level{}
	}
	if ask.Qty < 0 || bid.Qty < 0 || ask.Price < 0 || bid.Price < 0 {
		return ask, bid, fmt.Errorf("%w: negative price or size", ErrFormat)
	}
	return ask, bid, nil
}

func appendLevel(levels []market.Level, l market.Level) []market.Level {
	if l.Qty == 0 {
		return levels
	}
	return append(levels, l)
}
