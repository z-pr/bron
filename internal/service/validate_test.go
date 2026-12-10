package service

import (
	"testing"

	"github.com/z-pr/bron/pkg/validate"
)

func TestNormalizePage(t *testing.T) {
	for _, tc := range []struct {
		name       string
		inOffset   uint64
		inLimit    uint64
		wantOffset uint64
		wantLimit  uint64
		wantCode   string
	}{
		{name: "defaults", wantOffset: 0, wantLimit: DefaultPageLimit},
		{name: "limit clamped", inLimit: 18446744073709551615, wantLimit: MaxPageLimit},
		{name: "valid pair", inOffset: 10, inLimit: 5, wantOffset: 10, wantLimit: 5},
		{name: "offset too large", inOffset: MaxPageOffset + 1, wantCode: validate.CodeTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			off, lim, fe := normalizePage(tc.inOffset, tc.inLimit)
			if tc.wantCode != "" {
				if fe == nil || fe.Code != tc.wantCode {
					t.Fatalf("got %v, want code %s", fe, tc.wantCode)
				}
				return
			}
			if fe != nil {
				t.Fatalf("unexpected error: %v", fe)
			}
			if off != tc.wantOffset || lim != tc.wantLimit {
				t.Fatalf("got (%d, %d), want (%d, %d)", off, lim, tc.wantOffset, tc.wantLimit)
			}
		})
	}
}
