package lobster

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/Victor3563/Fillcheck/internal/market"
)

const (
	columnsPerLevel = 4
	emptyAskPrice   = 9_999_999_999
	emptyBidPrice   = -9_999_999_999
)

// ParseOrderbook reads an orderbook file. Row k is the book after event k of the message file.
// Snapshots are read-only. Consecutive rows can share unchanged sides.
func ParseOrderbook(r io.Reader) ([]market.Depth, int, error) {
	return readSnapshots(r, 0)
}

func readSnapshots(r io.Reader, capacity int) ([]market.Depth, int, error) {
	snapshots := make([]market.Depth, 0, capacity)
	var scratch, previous market.Depth
	var levels int
	err := eachLine(r, func(line string, _ int) error {
		n, err := parseOrderbookLine(line, &scratch)
		if err != nil {
			return err
		}
		if levels == 0 {
			levels = n
		}
		if n != levels {
			return fmt.Errorf("%w: %d levels, earlier rows have %d", ErrFormat, n, levels)
		}
		previous.Asks = snapshotSide(previous.Asks, scratch.Asks)
		previous.Bids = snapshotSide(previous.Bids, scratch.Bids)
		snapshots = append(snapshots, previous)
		return nil
	})
	if err != nil {
		return nil, 0, fmt.Errorf("orderbook file: %w", err)
	}
	return snapshots, levels, nil
}

func snapshotSide(previous, current []market.Level) []market.Level {
	if slices.Equal(previous, current) {
		return previous
	}
	return slices.Clone(current)
}

func parseOrderbookLine(line string, depth *market.Depth) (int, error) {
	depth.Asks = depth.Asks[:0]
	depth.Bids = depth.Bids[:0]
	var pair [columnsPerLevel]int64
	count := 0
	for field := range strings.SplitSeq(strings.TrimSpace(line), ",") {
		v, err := strconv.ParseInt(field, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("%w: column %d: %q is not an integer", ErrFormat, count+1, field)
		}
		pair[count%columnsPerLevel] = v
		count++
		if count%columnsPerLevel != 0 {
			continue
		}
		ask, bid, err := levelPair(pair[:])
		if err != nil {
			return 0, fmt.Errorf("level %d: %w", count/columnsPerLevel, err)
		}
		depth.Asks = appendLevel(depth.Asks, ask)
		depth.Bids = appendLevel(depth.Bids, bid)
	}
	if count%columnsPerLevel != 0 {
		return 0, fmt.Errorf("%w: %d columns is not a multiple of %d", ErrFormat, count, columnsPerLevel)
	}
	return count / columnsPerLevel, nil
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
