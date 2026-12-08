package domain

import (
	"encoding/json/v2"
	"testing"
	"time"
	"uuid"
)

type nullJSONFixture struct {
	Req  Null[string]    `json:"req"`
	Opt  Null[uuid.UUID] `json:"opt,omitzero"`
	Num  Null[int16]     `json:"num,omitzero"`
	Amt  Null[float64]   `json:"amt,omitzero"`
	Time Null[time.Time] `json:"time,omitzero"`
}

func TestNullJSON(t *testing.T) {
	id := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")
	ts := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

	empty := nullJSONFixture{}
	b, err := json.Marshal(empty)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"req":null}` {
		t.Fatalf("empty marshal = %s, want {\"req\":null}", b)
	}

	full := nullJSONFixture{
		Req:  Some("hello"),
		Opt:  Some(id),
		Num:  Some(int16(3)),
		Amt:  Some(99.5),
		Time: Some(ts),
	}
	b, err = json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}

	var dec nullJSONFixture
	if err := json.Unmarshal(b, &dec); err != nil {
		t.Fatal(err)
	}
	if !dec.Req.Valid || dec.Req.Val != "hello" ||
		!dec.Opt.Valid || dec.Opt.Val != id ||
		!dec.Num.Valid || dec.Num.Val != 3 ||
		!dec.Amt.Valid || dec.Amt.Val != 99.5 ||
		!dec.Time.Valid || !dec.Time.Val.Equal(ts) {
		t.Fatalf("round-trip mismatch: %+v", dec)
	}

	var withNulls nullJSONFixture
	if err := json.Unmarshal([]byte(`{"req":null,"opt":null}`), &withNulls); err != nil {
		t.Fatal(err)
	}
	if withNulls.Req.Valid || withNulls.Opt.Valid || withNulls.Num.Valid {
		t.Fatalf("expected invalid fields: %+v", withNulls)
	}
}

func TestNullSQLScanAndValue(t *testing.T) {
	id := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")
	ts := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

	var s Null[string]
	if err := s.Scan("abc"); err != nil || !s.Valid || s.Val != "abc" {
		t.Fatalf("Scan string = (%+v, %v)", s, err)
	}
	if err := s.Scan(nil); err != nil || s.Valid || s.Val != "" {
		t.Fatalf("Scan nil = (%+v, %v)", s, err)
	}
	if v, err := Some("abc").Value(); err != nil || v != "abc" {
		t.Fatalf("Value string = (%v, %v)", v, err)
	}
	if v, err := None[string]().Value(); err != nil || v != nil {
		t.Fatalf("Value none = (%v, %v)", v, err)
	}

	var u Null[uuid.UUID]
	if err := u.Scan(id.String()); err != nil || !u.Valid || u.Val != id {
		t.Fatalf("Scan uuid = (%+v, %v)", u, err)
	}
	if v, err := Some(id).Value(); err != nil || v != id.String() {
		t.Fatalf("Value uuid = (%v, %v)", v, err)
	}

	var n Null[int16]
	if err := n.Scan(int64(4)); err != nil || !n.Valid || n.Val != 4 {
		t.Fatalf("Scan int16 = (%+v, %v)", n, err)
	}
	if v, err := Some(int16(4)).Value(); err != nil || v != int64(4) {
		t.Fatalf("Value int16 = (%v, %v)", v, err)
	}

	var f Null[float64]
	if err := f.Scan(12.5); err != nil || !f.Valid || f.Val != 12.5 {
		t.Fatalf("Scan float64 = (%+v, %v)", f, err)
	}
	if v, err := Some(12.5).Value(); err != nil || v != 12.5 {
		t.Fatalf("Value float64 = (%v, %v)", v, err)
	}

	var tm Null[time.Time]
	if err := tm.Scan(ts); err != nil || !tm.Valid || !tm.Val.Equal(ts) {
		t.Fatalf("Scan time = (%+v, %v)", tm, err)
	}
	if v, err := Some(ts).Value(); err != nil || v != ts {
		t.Fatalf("Value time = (%v, %v)", v, err)
	}

	var et Null[StaffActivityEntityType]
	if err := et.Scan("hotel"); err != nil || !et.Valid || et.Val != EntityHotel {
		t.Fatalf("Scan entity type = (%+v, %v)", et, err)
	}
	if v, err := Some(EntityHotel).Value(); err != nil || v != "hotel" {
		t.Fatalf("Value entity type = (%v, %v)", v, err)
	}
}
