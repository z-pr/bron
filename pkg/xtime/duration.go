package xtime

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

var ErrInvalidDuration = errors.New("invalid duration")

const (
	Day   = 24 * time.Hour
	Week  = 7 * Day
	Month = 30 * Day
	Year  = 365 * Day
)

type Duration time.Duration

var unitMap = map[string]time.Duration{
	"ns": time.Nanosecond,
	"us": time.Microsecond,
	"µs": time.Microsecond,
	"μs": time.Microsecond,
	"ms": time.Millisecond,
	"s":  time.Second,
	"m":  time.Minute,
	"h":  time.Hour,
	"d":  Day,
	"w":  Week,
	"mo": Month,
	"y":  Year,
}

func ParseDuration(s string) (Duration, error) {
	orig := s
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("%w: empty duration", ErrInvalidDuration)
	}

	neg := false
	if s[0] == '-' || s[0] == '+' {
		neg = s[0] == '-'
		s = s[1:]
	}
	if s == "" {
		return 0, fmt.Errorf("%w: %q", ErrInvalidDuration, orig)
	}

	var total float64
	for s != "" {
		numEnd := 0
		dotSeen := false
		for numEnd < len(s) {
			c := s[numEnd]
			if c >= '0' && c <= '9' {
				numEnd++
				continue
			}
			if c == '.' && !dotSeen {
				dotSeen = true
				numEnd++
				continue
			}
			break
		}
		if numEnd == 0 || (numEnd == 1 && s[0] == '.') {
			return 0, fmt.Errorf("%w: %q", ErrInvalidDuration, orig)
		}

		numVal, err := strconv.ParseFloat(s[:numEnd], 64)
		if err != nil {
			return 0, fmt.Errorf("%w: %q", ErrInvalidDuration, orig)
		}
		s = s[numEnd:]

		unitEnd := 0
		for unitEnd < len(s) && (s[unitEnd] < '0' || s[unitEnd] > '9') && s[unitEnd] != '.' {
			unitEnd++
		}
		if unitEnd == 0 {
			return 0, fmt.Errorf("%w: missing unit in %q", ErrInvalidDuration, orig)
		}

		unit, ok := unitMap[s[:unitEnd]]
		if !ok {
			return 0, fmt.Errorf("%w: unknown unit %q", ErrInvalidDuration, s[:unitEnd])
		}
		s = s[unitEnd:]

		total += numVal * float64(unit)
		if math.IsInf(total, 0) || math.IsNaN(total) || total > float64(math.MaxInt64) {
			return 0, fmt.Errorf("%w: overflow in %q", ErrInvalidDuration, orig)
		}
	}

	d := time.Duration(math.Round(total))
	if neg {
		d = -d
	}

	return Duration(d), nil
}

func (d Duration) Std() time.Duration {
	return time.Duration(d)
}

func (d Duration) IsZero() bool {
	return d == 0
}

func (d Duration) MarshalText() ([]byte, error) {
	std := time.Duration(d)
	switch {
	case std == 0:
		return []byte("0s"), nil
	case std%Year == 0:
		return []byte(strconv.FormatInt(int64(std/Year), 10) + "y"), nil
	case std%Week == 0:
		return []byte(strconv.FormatInt(int64(std/Week), 10) + "w"), nil
	case std%Day == 0:
		return []byte(strconv.FormatInt(int64(std/Day), 10) + "d"), nil
	default:
		return []byte(std.String()), nil
	}
}

func (d *Duration) UnmarshalText(b []byte) error {
	parsed, err := ParseDuration(string(b))
	if err != nil {
		return err
	}

	*d = parsed
	return nil
}
