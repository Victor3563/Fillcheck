package lobster

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/Victor3563/Fillcheck/internal/market"
)

const (
	messageColumns = 6
	nsDigits       = 9
	nsPerSecond    = 1_000_000_000
	maxLineBytes   = 1 << 20
	directionBuy   = 1
	directionSell  = -1
)

var ErrFormat = errors.New("lobster format")

// ParseMessages reads a whole message file. Event.Seq is the zero-based row number.
func ParseMessages(r io.Reader) ([]market.Event, error) {
	var events []market.Event
	err := eachLine(r, func(line string, row int) error {
		ev, err := ParseMessageLine(line, row)
		if err != nil {
			return err
		}
		events = append(events, ev)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("message file: %w", err)
	}
	return events, nil
}

// ParseMessageLine parses one row of a message file into a validated event with the given Seq.
func ParseMessageLine(line string, seq int) (market.Event, error) {
	fields := strings.Split(strings.TrimSpace(line), ",")
	if len(fields) != messageColumns {
		return market.Event{}, fmt.Errorf("%w: want %d columns, got %d", ErrFormat, messageColumns, len(fields))
	}
	ts, err := parseTime(fields[0])
	if err != nil {
		return market.Event{}, err
	}
	ints, err := parseInts(fields[1:])
	if err != nil {
		return market.Event{}, err
	}
	ev := market.Event{
		Seq:     seq,
		Time:    ts,
		Type:    eventTypeOf(ints[0]),
		OrderID: market.OrderID(ints[1]),
		Size:    market.Qty(ints[2]),
		Price:   market.Price(ints[3]),
		Side:    sideOf(ints[4]),
	}
	if ev.Type == market.Halt {
		ev.Side = market.SideUnknown
	}
	if err := ev.Validate(); err != nil {
		return market.Event{}, fmt.Errorf("%w: %w", ErrFormat, err)
	}
	return ev, nil
}

func parseTime(field string) (market.Timestamp, error) {
	secPart, fracPart, _ := strings.Cut(field, ".")
	sec, err := strconv.ParseInt(secPart, 10, 64)
	if err != nil || sec < 0 || len(fracPart) > nsDigits {
		return 0, fmt.Errorf("%w: time %q", ErrFormat, field)
	}
	var frac int64
	if fracPart != "" {
		frac, err = strconv.ParseInt(fracPart+strings.Repeat("0", nsDigits-len(fracPart)), 10, 64)
		if err != nil || frac < 0 {
			return 0, fmt.Errorf("%w: time %q", ErrFormat, field)
		}
	}
	const maxSeconds = 1 << 32
	if sec >= maxSeconds {
		return 0, fmt.Errorf("%w: time %q out of range", ErrFormat, field)
	}
	return market.Timestamp(sec*nsPerSecond + frac), nil
}

func parseInts(fields []string) ([]int64, error) {
	values := make([]int64, len(fields))
	for i, f := range fields {
		v, err := strconv.ParseInt(f, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%w: column %d: %q is not an integer", ErrFormat, i+2, f)
		}
		values[i] = v
	}
	return values, nil
}

func eventTypeOf(code int64) market.EventType {
	if code < int64(market.Submission) || code > int64(market.Halt) {
		return market.EventUnknown
	}
	return market.EventType(code)
}

func sideOf(direction int64) market.Side {
	switch direction {
	case directionBuy:
		return market.Buy
	case directionSell:
		return market.Sell
	default:
		return market.SideUnknown
	}
}

func eachLine(r io.Reader, handle func(line string, row int) error) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, bufio.MaxScanTokenSize), maxLineBytes)
	row := 0
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		if err := handle(line, row); err != nil {
			return fmt.Errorf("line %d: %w", row+1, err)
		}
		row++
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read: %w", err)
	}
	return nil
}
