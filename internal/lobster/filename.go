package lobster

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/Victor3563/Fillcheck/internal/market"
)

// FileName describes the conventional LOBSTER file name
// TICKER_YYYY-MM-DD_STARTMS_ENDMS_{message|orderbook}_LEVELS.csv.
type FileName struct {
	Ticker string
	Date   string
	Start  market.Timestamp
	End    market.Timestamp
	Kind   string
	Levels int
}

const (
	KindMessage   = "message"
	KindOrderbook = "orderbook"
	nsPerMilli    = 1_000_000
)

var fileNamePattern = regexp.MustCompile(`^([A-Za-z0-9.\-]+)_(\d{4}-\d{2}-\d{2})_(\d+)_(\d+)_(message|orderbook)_(\d+)\.csv$`)

func ParseFileName(path string) (FileName, error) {
	m := fileNamePattern.FindStringSubmatch(filepath.Base(path))
	if m == nil {
		return FileName{}, fmt.Errorf("%w: %q does not follow TICKER_DATE_START_END_KIND_LEVELS.csv", ErrFormat, filepath.Base(path))
	}
	start, errStart := strconv.ParseInt(m[3], 10, 64)
	end, errEnd := strconv.ParseInt(m[4], 10, 64)
	levels, errLevels := strconv.Atoi(m[6])
	if errStart != nil || errEnd != nil || errLevels != nil {
		return FileName{}, fmt.Errorf("%w: numbers in %q out of range", ErrFormat, filepath.Base(path))
	}
	return FileName{
		Ticker: m[1],
		Date:   m[2],
		Start:  market.Timestamp(start * nsPerMilli),
		End:    market.Timestamp(end * nsPerMilli),
		Kind:   m[5],
		Levels: levels,
	}, nil
}

func (f FileName) String() string {
	return fmt.Sprintf("%s_%s_%d_%d_%s_%d.csv",
		f.Ticker, f.Date, int64(f.Start)/nsPerMilli, int64(f.End)/nsPerMilli, f.Kind, f.Levels)
}

func (f FileName) WithKind(kind string) FileName {
	f.Kind = kind
	return f
}
