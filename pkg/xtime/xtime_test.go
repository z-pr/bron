package xtime

import (
	"encoding/json/v2"
	"errors"
	"testing"
	"time"
)

func TestDate(t *testing.T) {
	d, err := ParseDate("2026-12-20")
	if err != nil {
		t.Fatalf("ParseDate: %v", err)
	}
	if d.Year() != 2026 || d.Month() != time.December || d.Day() != 20 {
		t.Fatalf("unexpected date: %v", d)
	}
	if !d.Before(d.AddDays(1)) || !d.AddDays(1).After(d) || !d.Equal(NewDate(2026, 12, 20)) {
		t.Fatalf("date comparison failed: %v", d)
	}

	type payload struct {
		D Date `json:"d"`
	}
	b, err := json.Marshal(payload{D: d})
	if err != nil || string(b) != `{"d":"2026-12-20"}` {
		t.Fatalf("json.Marshal = (%q, %v)", b, err)
	}

	var decoded payload
	if err := json.Unmarshal(b, &decoded); err != nil || !decoded.D.Equal(d) {
		t.Fatalf("json.Unmarshal = (%+v, %v)", decoded, err)
	}

	if err := json.Unmarshal([]byte(`{"d":"20-12-2026"}`), &decoded); !errors.Is(err, ErrInvalidDate) {
		t.Fatalf("invalid date err = %v, want ErrInvalidDate", err)
	}

	var scanned Date
	if err := scanned.Scan(time.Date(2026, 12, 21, 15, 30, 0, 0, time.UTC)); err != nil || !scanned.Equal(NewDate(2026, 12, 21)) {
		t.Fatalf("Scan(time.Time) = (%v, %v)", scanned, err)
	}
	if err := scanned.Scan("2026-12-22"); err != nil || !scanned.Equal(NewDate(2026, 12, 22)) {
		t.Fatalf("Scan(string) = (%v, %v)", scanned, err)
	}
	if err := scanned.Scan([]byte("2026-12-23")); err != nil || !scanned.Equal(NewDate(2026, 12, 23)) {
		t.Fatalf("Scan([]byte) = (%v, %v)", scanned, err)
	}
	if err := scanned.Scan(nil); err != nil || !scanned.IsZero() {
		t.Fatalf("Scan(nil) = (%v, %v)", scanned, err)
	}
	if v, err := NewDate(2026, 12, 20).Value(); err != nil || v == nil {
		t.Fatalf("Value() = (%v, %v)", v, err)
	}
}

func TestDuration(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want time.Duration
	}{
		{in: "15m", want: 15 * time.Minute},
		{in: "1h", want: time.Hour},
		{in: "15d", want: 15 * Day},
		{in: "2w", want: 2 * Week},
		{in: "3mo", want: 3 * Month},
		{in: "1y", want: Year},
		{in: "1d12h30m", want: Day + 12*time.Hour + 30*time.Minute},
		{in: "-5s", want: -5 * time.Second},
	} {
		got, err := ParseDuration(tc.in)
		if err != nil {
			t.Fatalf("ParseDuration(%q): %v", tc.in, err)
		}
		if got.Std() != tc.want {
			t.Fatalf("ParseDuration(%q) = %v, want %v", tc.in, got.Std(), tc.want)
		}
	}

	for _, bad := range []string{"", "10", "10x", "abc", "-"} {
		if _, err := ParseDuration(bad); !errors.Is(err, ErrInvalidDuration) {
			t.Fatalf("ParseDuration(%q) = %v, want ErrInvalidDuration", bad, err)
		}
	}

	type payload struct {
		TTL Duration `json:"ttl"`
	}
	b, err := json.Marshal(payload{TTL: Duration(15 * Day)})
	if err != nil || string(b) != `{"ttl":"15d"}` {
		t.Fatalf("json.Marshal = (%q, %v)", b, err)
	}

	var decoded payload
	if err := json.Unmarshal([]byte(`{"ttl":"15d"}`), &decoded); err != nil || decoded.TTL.Std() != 15*Day {
		t.Fatalf("json.Unmarshal = (%+v, %v)", decoded, err)
	}
}
