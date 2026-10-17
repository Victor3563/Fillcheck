package lobster

import (
	"bufio"
	"fmt"
	"io"

	"github.com/Victor3563/Fillcheck/internal/market"
)

func WriteMessages(w io.Writer, events []market.Event) error {
	bw := bufio.NewWriter(w)
	for _, ev := range events {
		sec, ns := int64(ev.Time)/nsPerSecond, int64(ev.Time)%nsPerSecond
		if _, err := fmt.Fprintf(bw, "%d.%09d,%d,%d,%d,%d,%d\n",
			sec, ns, ev.Type, ev.OrderID, ev.Size, ev.Price, direction(ev.Side)); err != nil {
			return fmt.Errorf("write message: %w", err)
		}
	}
	return flush(bw)
}

func WriteOrderbook(w io.Writer, snapshots []market.Depth, levels int) error {
	bw := bufio.NewWriter(w)
	for _, d := range snapshots {
		for i := range levels {
			if i > 0 {
				if err := bw.WriteByte(','); err != nil {
					return fmt.Errorf("write orderbook: %w", err)
				}
			}
			ask := levelOrEmpty(d.Asks, i, emptyAskPrice)
			bid := levelOrEmpty(d.Bids, i, emptyBidPrice)
			if _, err := fmt.Fprintf(bw, "%d,%d,%d,%d", ask.Price, ask.Qty, bid.Price, bid.Qty); err != nil {
				return fmt.Errorf("write orderbook: %w", err)
			}
		}
		if err := bw.WriteByte('\n'); err != nil {
			return fmt.Errorf("write orderbook: %w", err)
		}
	}
	return flush(bw)
}

func levelOrEmpty(levels []market.Level, i int, emptyPrice market.Price) market.Level {
	if i < len(levels) {
		return levels[i]
	}
	return market.Level{Price: emptyPrice}
}

func direction(s market.Side) int {
	if s == market.Sell {
		return directionSell
	}
	return directionBuy
}

func flush(bw *bufio.Writer) error {
	if err := bw.Flush(); err != nil {
		return fmt.Errorf("flush: %w", err)
	}
	return nil
}
