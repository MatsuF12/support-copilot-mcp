package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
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

func TestConfirm(t *testing.T) {
	tests := []struct {
		name      string
		preKey    string
		key       string
		proposal  string
		wantErr   error
		wantCount int
		wantCents int64
	}{
		{name: "normal confirmation", key: "key-a", proposal: "prop-1", wantCount: 1, wantCents: 2500},
		{name: "same key returns same result", preKey: "key-a", key: "key-a", proposal: "prop-1", wantCount: 1, wantCents: 2500},
		{name: "different key on confirmed proposal", preKey: "key-a", key: "key-b", proposal: "prop-1", wantErr: ErrAlreadyConfirmed, wantCount: 1, wantCents: 2500},
		{name: "key reused by another proposal", preKey: "key-a", key: "key-a", proposal: "prop-2", wantErr: ErrKeyReused, wantCount: 1, wantCents: 2500},
		{name: "unknown proposal", key: "key-a", proposal: "prop-999", wantErr: ErrProposalNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestStore(t)
			for i := 0; i < 2; i++ {
				if _, err := s.ProposeRefund(context.Background(), "case-1", 2500); err != nil {
					t.Fatal(err)
				}
			}
			if tt.preKey != "" {
				if _, err := s.Confirm(context.Background(), "prop-1", tt.preKey); err != nil {
					t.Fatal(err)
				}
			}
			r, err := s.Confirm(context.Background(), tt.proposal, tt.key)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && (r.ProposalID != tt.proposal || r.AmountCents != 2500) {
				t.Errorf("refund = %+v", r)
			}
			c, _ := s.GetCase(context.Background(), "case-1")
			if c.RefundCount != tt.wantCount || c.RefundedCents != tt.wantCents {
				t.Errorf("case count=%d cents=%d, want %d and %d", c.RefundCount, c.RefundedCents, tt.wantCount, tt.wantCents)
			}
		})
	}
}

func TestConfirmConcurrentRefundsOnce(t *testing.T) {
	s := newTestStore(t)
	p, err := s.ProposeRefund(context.Background(), "case-1", 2500)
	if err != nil {
		t.Fatal(err)
	}

	const workers = 50
	var wg sync.WaitGroup
	start := make(chan struct{})
	var mu sync.Mutex
	successes := 0
	var unexpected []error

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, err := s.Confirm(context.Background(), p.ID, fmt.Sprintf("key-%d", i))
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				successes++
			} else if !errors.Is(err, ErrAlreadyConfirmed) {
				unexpected = append(unexpected, err)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	if successes != 1 {
		t.Errorf("successes = %d, want 1", successes)
	}
	for _, err := range unexpected {
		t.Errorf("unexpected error: %v", err)
	}
	c, _ := s.GetCase(context.Background(), "case-1")
	if c.RefundCount != 1 || c.RefundedCents != 2500 {
		t.Errorf("case count=%d cents=%d, want 1 and 2500", c.RefundCount, c.RefundedCents)
	}
}
