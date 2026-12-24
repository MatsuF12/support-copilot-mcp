package main

import (
	"context"
	"errors"
	"testing"
)

func TestGetCase(t *testing.T) {
	s := NewStore()
	if err := s.AddCase(context.Background(), Case{ID: "case-1", OrderTotalCents: 10000}); err != nil {
		t.Fatal(err)
	}
	c, err := s.GetCase(context.Background(), "case-1")
	if err != nil {
		t.Fatal(err)
	}
	if c.OrderTotalCents != 10000 {
		t.Fatal(c.OrderTotalCents)
	}
	_, err = s.GetCase(context.Background(), "case-404")
	if err == nil {
		t.Fatal("Expect error")
	}
	_, err = s.GetCase(context.Background(), "test-get-case-not-found-is-sentinel")
	if !errors.Is(err, ErrCaseNotFound) {
		t.Fatal(err)
	}
}

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s := NewStore()
	if err := s.AddCase(context.Background(), Case{ID: "case-1", OrderID: "order-1", OrderTotalCents: 10000}); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestProposeRefund(t *testing.T) {
	tests := []struct {
		name         string
		caseID       string
		refundAmount int64
		refundErr    error
	}{
		{name: "partial amount", caseID: "case-1", refundAmount: 2500, refundErr: nil},
		{name: "exactly the order total", caseID: "case-1", refundAmount: 10000, refundErr: nil},
		{name: "zero", caseID: "case-1", refundAmount: 0, refundErr: ErrInvalidAmount},
		{name: "negative", caseID: "case-1", refundAmount: -1, refundErr: ErrInvalidAmount},
		{name: "above the order total", caseID: "case-1", refundAmount: 10001, refundErr: ErrInvalidAmount},
		{name: "unknown case", caseID: "case-404", refundAmount: 100, refundErr: ErrCaseNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestStore(t)
			p, err := s.ProposeRefund(context.Background(), tt.caseID, tt.refundAmount)
			if !errors.Is(err, tt.refundErr) {
				t.Fatalf("error = %v, want %v", err, tt.refundErr)
			}
			if tt.refundErr == nil {
				if p.Status != StatusPending {
					t.Errorf("status = %v, want %v", p.Status, StatusPending)
				}
				if p.AmountCents != tt.refundAmount {
					t.Errorf("amount = %d, want %d", p.AmountCents, tt.refundAmount)
				}
			}
			c, _ := s.GetCase(context.Background(), tt.caseID)
			if c.RefundCount != 0 || c.RefundedCents != 0 {
				t.Errorf("case moved money: count=%d cents=%d", c.RefundCount, c.RefundedCents)
			}
		})
	}
}
