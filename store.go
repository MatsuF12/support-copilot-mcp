package main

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
		return Proposal{}, fmt.Errorf("refund of %d cents: %w", amountCents, ErrInvalidAmount)
	}

	s.nextID++
	id := fmt.Sprintf("prop-%d", s.nextID)
	rec := proposalRecord{proposal: Proposal{ID: id, CaseID: caseID, AmountCents: amountCents, Status: StatusPending}, key: "", refund: Refund{}}
	s.proposals[id] = &rec
	proposal := s.proposals[id].proposal
	return proposal, nil
}
