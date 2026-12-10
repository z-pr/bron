package service

import "github.com/z-pr/bron/pkg/validate"

const (
	DefaultPageLimit = 20
	MaxPageLimit     = 100
	MaxPageOffset    = 1 << 24

	webURLMax = 254
)

func normalizePage(offset, limit uint64) (uint64, uint64, *validate.FieldError) {
	if offset > MaxPageOffset {
		return 0, 0, &validate.FieldError{Field: "offset", Code: validate.CodeTooLarge}
	}

	switch {
	case limit == 0:
		limit = DefaultPageLimit
	case limit > MaxPageLimit:
		limit = MaxPageLimit
	}

	return offset, limit, nil
}
