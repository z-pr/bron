package domain

import (
	"database/sql"
	"database/sql/driver"
	"encoding"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"unsafe"
)

type Null[T any] struct {
	Val   T
	Valid bool
}

func Some[T any](v T) Null[T] {
	return Null[T]{Val: v, Valid: true}
}

func None[T any]() Null[T] {
	return Null[T]{}
}

func (n Null[T]) IsZero() bool {
	return !n.Valid
}

func (n Null[T]) MarshalJSONTo(enc *jsontext.Encoder) error {
	if !n.Valid {
		return enc.WriteToken(jsontext.Null)
	}

	return json.MarshalEncode(enc, n.Val)
}

func (n *Null[T]) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	if dec.PeekKind() == 'n' {
		if _, err := dec.ReadToken(); err != nil {
			return err
		}

		var zero T
		n.Val = zero
		n.Valid = false

		return nil
	}

	var v T
	if err := json.UnmarshalDecode(dec, &v); err != nil {
		return err
	}

	n.Val = v
	n.Valid = true

	return nil
}

func (n *Null[T]) Scan(src any) error {
	if src == nil {
		var zero T
		n.Val = zero
		n.Valid = false

		return nil
	}

	if sc, ok := any(&n.Val).(sql.Scanner); ok {
		if err := sc.Scan(src); err != nil {
			return err
		}

		n.Valid = true

		return nil
	}

	if driver.IsValue(n.Val) {
		var sn sql.Null[T]
		if err := sn.Scan(src); err != nil {
			return err
		}

		n.Val = sn.V
		n.Valid = sn.Valid

		return nil
	}

	if tu, ok := any(&n.Val).(encoding.TextUnmarshaler); ok {
		switch v := src.(type) {
		case string:
			if err := tu.UnmarshalText(
				unsafe.Slice(unsafe.StringData(v), len(v)),
			); err != nil {
				return err
			}

			n.Valid = true

			return nil
		case []byte:
			if err := tu.UnmarshalText(v); err != nil {
				return err
			}

			n.Valid = true

			return nil
		default:
			return fmt.Errorf("cannot scan %T into %T", src, n.Val)
		}
	}

	var sn sql.Null[T]
	if err := sn.Scan(src); err != nil {
		return err
	}

	n.Val = sn.V
	n.Valid = sn.Valid

	return nil
}

func (n Null[T]) Value() (driver.Value, error) {
	if !n.Valid {
		return nil, nil
	}

	if valuer, ok := any(n.Val).(driver.Valuer); ok {
		return valuer.Value()
	}

	if driver.IsValue(n.Val) {
		return n.Val, nil
	}

	if tm, ok := any(n.Val).(encoding.TextMarshaler); ok {
		b, err := tm.MarshalText()
		if err != nil {
			return nil, err
		}

		return string(b), nil
	}

	return sql.Null[T]{V: n.Val, Valid: true}.Value()
}
