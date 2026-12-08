//go:build integration

package repository

import (
	"errors"
	"testing"
	"uuid"
)

func TestGetUserAccount(t *testing.T) {
	h := newHarness(t, liveTTL)
	u1 := h.client(t)

	if err := h.r.TopUpAccountBalanceByUserID(h.ctx, u1, 250.5); err != nil {
		t.Fatalf("TopUpAccountBalanceByUserID: %v", err)
	}

	acc, err := h.r.GetUserAccount(h.ctx, u1)
	if err != nil {
		t.Fatalf("GetUserAccount: %v", err)
	}
	if acc.ID == uuid.Nil() || acc.Balance != 250.5 {
		t.Fatalf("unexpected account: %+v", acc)
	}

	if _, err := h.r.GetUserAccount(h.ctx, uuid.New()); !errors.Is(err, ErrAccountNotFound) {
		t.Errorf("unknown user err = %v, want ErrAccountNotFound", err)
	}

	if err := h.r.DeleteUserPurge(h.ctx, u1); err != nil {
		t.Fatalf("DeleteUserPurge: %v", err)
	}

	if _, err := h.r.GetUserAccount(h.ctx, u1); !errors.Is(err, ErrAccountNotFound) {
		t.Errorf("deleted user err = %v, want ErrAccountNotFound", err)
	}
}

func TestGetUserTopUp(t *testing.T) {
	h := newHarness(t, liveTTL)
	u1 := h.client(t)
	u2 := h.client(t)

	if err := h.r.TopUpAccountBalanceByUserID(h.ctx, u1, 100); err != nil {
		t.Fatalf("TopUpAccountBalanceByUserID: %v", err)
	}

	tps, err := h.r.GetTopUpsByUserID(h.ctx, u1, 0, 10)
	if err != nil || len(tps) != 1 {
		t.Fatalf("GetTopUpsByUserID = (%+v, %v)", tps, err)
	}

	got, err := h.r.GetUserTopUp(h.ctx, tps[0].ID, u1)
	if err != nil {
		t.Fatalf("GetUserTopUp: %v", err)
	}
	if got.ID != tps[0].ID || got.Amount != 100 {
		t.Fatalf("unexpected top-up: %+v", got)
	}

	if _, err := h.r.GetUserTopUp(h.ctx, tps[0].ID, u2); !errors.Is(err, ErrTopUpNotFound) {
		t.Errorf("other user err = %v, want ErrTopUpNotFound", err)
	}

	if _, err := h.r.GetUserTopUp(h.ctx, uuid.New(), u1); !errors.Is(err, ErrTopUpNotFound) {
		t.Errorf("missing id err = %v, want ErrTopUpNotFound", err)
	}

	if err := h.r.DeleteUserPurge(h.ctx, u1); err != nil {
		t.Fatalf("DeleteUserPurge: %v", err)
	}

	if _, err := h.r.GetUserTopUp(h.ctx, tps[0].ID, u1); !errors.Is(err, ErrTopUpNotFound) {
		t.Errorf("deleted owner err = %v, want ErrTopUpNotFound", err)
	}
}
