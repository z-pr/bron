package handler

import (
	"errors"
	"testing"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/pkg/validate"
)

func TestParsePage(t *testing.T) {
	for _, tc := range []struct {
		query      map[string][]string
		name       string
		wantOffset uint64
		wantLimit  uint64
		wantFields int
	}{
		{name: "omitted", wantOffset: 0, wantLimit: 0},
		{name: "limit alone", query: q("limit", "5"), wantOffset: 0, wantLimit: 5},
		{name: "offset alone", query: q("offset", "30"), wantOffset: 30, wantLimit: 0},
		{name: "both", query: q("limit", "5", "offset", "10"), wantOffset: 10, wantLimit: 5},
		{name: "max uint limit passes through", query: q("limit", "18446744073709551615"), wantLimit: 18446744073709551615},
		{name: "bad limit", query: q("limit", "abc"), wantFields: 1},
		{name: "zero limit", query: q("limit", "0"), wantFields: 1},
		{name: "negative limit", query: q("limit", "-5"), wantFields: 1},
		{name: "bad offset", query: q("offset", "x"), wantFields: 1},
		{name: "overflowing offset", query: q("offset", "99999999999999999999"), wantFields: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			off, lim, fields := parsePage(tc.query)

			if tc.wantFields != 0 {
				if len(fields) != tc.wantFields {
					t.Fatalf(
						"got %d field errors, want %d (%v)",
						len(fields),
						tc.wantFields,
						fields,
					)
				}
				return
			}
			if len(fields) != 0 {
				t.Fatalf("unexpected field errors: %v", fields)
			}
			if off != tc.wantOffset || lim != tc.wantLimit {
				t.Fatalf("got offset=%d limit=%d, want offset=%d limit=%d",
					off, lim, tc.wantOffset, tc.wantLimit)
			}
		})
	}
}

func q(kv ...string) map[string][]string {
	m := map[string][]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = []string{kv[i+1]}
	}
	return m
}

func TestParseID(t *testing.T) {
	if _, err := parseID("garbage"); !errors.Is(err, ErrInvalidUUIDFormat) {
		t.Fatalf("got %v", err)
	}
	id := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")
	if got, err := parseID(id.String()); err != nil || got != id {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestRequestDTOTagsCompile(t *testing.T) {
	_ = validate.Struct(&domain.UserLoginRequest{})
	_ = validate.Struct(&domain.UserRegisterRequest{})
	_ = validate.Struct(&domain.UserRefreshRequest{})
	_ = validate.Struct(&domain.UserRestoreRequest{})
	_ = validate.Struct(&domain.UserUpdatePassword{})
	_ = validate.Update(&domain.UserUpdate{})
	_ = validate.Update(&domain.HotelUpdate{})
	_ = validate.Struct(&topUpRequest{})
	_ = validate.Struct(&staffLoginRequest{})
	_ = validate.Struct(&staffCreateRequest{})
	_ = validate.Struct(&activateLinkRequest{})
	_ = validate.Struct(&hotelCreateRequest{})
	_ = validate.Struct(&hotelStatusRequest{})
	_ = validate.Struct(&roomClassCreateRequest{})
	_ = validate.Struct(&hotelRoomCreateRequest{})
	_ = validate.Update(&hotelRoomUpdateRequest{})
	_ = validate.Struct(&roomStatusRequest{})
	_ = validate.Struct(&hotelBookingCreateRequest{})
}
