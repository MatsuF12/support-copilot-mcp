package copilot

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

type ProposalStatus string

const StatusPending ProposalStatus = "pending"
const StatusConfirmed ProposalStatus = "confirmed"

type Case struct {
	ID              string
	OrderID         string
	OrderTotalCents int64
	RefundCount     int
	RefundedCents   int64
	CustomerText    string // entrada não confiável por ser escrito pelo cliente
}

type Proposal struct {
	ID          string         `json:"proposal_id"`
	CaseID      string         `json:"case_id"`
	AmountCents int64          `json:"amount_cents"`
	Status      ProposalStatus `json:"status"`
}

type Refund struct {
	ProposalID  string `json:"proposal_id"`
	CaseID      string `json:"case_id"`
	AmountCents int64  `json:"amount_cents"`
}

type proposalRecord struct {
	proposal Proposal
	key      string
	refund   Refund
}

type Store struct {
	mu        sync.Mutex
	cases     map[string]*Case
	proposals map[string]*proposalRecord
	keys      map[string]string
	nextID    int
}

var ErrCaseNotFound = errors.New("case not found")
var ErrProposalNotFound = errors.New("proposal not found")
var ErrInvalidAmount = errors.New("invalid amount")
var ErrKeyReused = errors.New("idempotency key already used by another proposal")
var ErrAlreadyConfirmed = errors.New("proposal already confirmed with a different key")
var ErrRefundExceedsTotal = errors.New("refunds would exceed order total")

func NewStore() *Store {
	return &Store{cases: make(map[string]*Case), proposals: make(map[string]*proposalRecord), keys: make(map[string]string)}
}

func (s *Store) AddCase(ctx context.Context, c Case) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cases[c.ID] = &c
	return nil
}

func (s *Store) GetCase(ctx context.Context, caseID string) (Case, error) {
	if err := ctx.Err(); err != nil {
		return Case{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	caseOK := s.cases[caseID]
	if caseOK == nil {
		return Case{}, fmt.Errorf("get case %q: %w", caseID, ErrCaseNotFound)
	}
	return *caseOK, nil
}

func (s *Store) ProposeRefund(ctx context.Context, caseID string, amountCents int64) (Proposal, error) {
	if err := ctx.Err(); err != nil {
		return Proposal{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	caseFound := s.cases[caseID]

	if caseFound == nil {
		return Proposal{}, fmt.Errorf("propose refund for %q: %w", caseID, ErrCaseNotFound)
	}
	if amountCents <= 0 || amountCents > caseFound.OrderTotalCents {
		return Proposal{}, fmt.Errorf("refund of %d cents on order of %d cents: %w", amountCents, caseFound.OrderTotalCents, ErrInvalidAmount)
	}

	s.nextID++
	id := fmt.Sprintf("prop-%d", s.nextID)
	rec := proposalRecord{proposal: Proposal{ID: id, CaseID: caseID, AmountCents: amountCents, Status: StatusPending}, key: "", refund: Refund{}}
	s.proposals[id] = &rec
	proposal := s.proposals[id].proposal
	return proposal, nil
}

// Confirm moves money exactly once per proposal. A retry with the same key returns the saved refund.
func (s *Store) Confirm(ctx context.Context, proposalID, idempotencyKey string) (Refund, error) {
	if err := ctx.Err(); err != nil {
		return Refund{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rec := s.proposals[proposalID]
	if rec == nil {
		return Refund{}, fmt.Errorf("confirm %q: %w", proposalID, ErrProposalNotFound)
	}
	if owner, used := s.keys[idempotencyKey]; used && owner != proposalID {
		return Refund{}, fmt.Errorf("confirm %q with key %q: %w", proposalID, idempotencyKey, ErrKeyReused)
	}
	if rec.proposal.Status == StatusConfirmed {
		if rec.key == idempotencyKey {
			return rec.refund, nil
		}
		return Refund{}, fmt.Errorf("confirm %q: %w", proposalID, ErrAlreadyConfirmed)
	}

	c := s.cases[rec.proposal.CaseID]
	if c.RefundedCents+rec.proposal.AmountCents > c.OrderTotalCents {
		return Refund{}, fmt.Errorf("confirm %q: %d refunded + %d requested > %d total: %w",
			proposalID, c.RefundedCents, rec.proposal.AmountCents, c.OrderTotalCents, ErrRefundExceedsTotal)
	}

	c.RefundedCents += rec.proposal.AmountCents
	c.RefundCount++
	rec.proposal.Status = StatusConfirmed
	rec.key = idempotencyKey
	rec.refund = Refund{ProposalID: proposalID, CaseID: rec.proposal.CaseID, AmountCents: rec.proposal.AmountCents}
	s.keys[idempotencyKey] = proposalID
	return rec.refund, nil
}
