package main

import (
	"context"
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

func NewStore() *Store {
	return &Store{cases: make(map[string]*Case), proposals: make(map[string]*proposalRecord), keys: make(map[string]string)}
}

func (s *Store) AddCase(ctx context.Context, c Case) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	s.cases[c.ID] = &c
	s.mu.Unlock()
	return nil
}
