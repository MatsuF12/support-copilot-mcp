package copilot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConfirmEndpoint(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	p1, err := store.ProposeRefund(ctx, "case-1", 2500)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := store.ProposeRefund(ctx, "case-1", 1000)
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(NewHandler(store))
	defer srv.Close()

	tests := []struct {
		name         string
		proposal     string
		key          string
		omitKey      bool
		wantStatus   int
		wantProposal string
	}{
		{name: "sem header", proposal: p1.ID, omitKey: true, wantStatus: http.StatusBadRequest},
		{name: "header só com espaços", proposal: p1.ID, key: "   ", wantStatus: http.StatusBadRequest},
		{name: "proposta desconhecida", proposal: "prop-999", key: "key-a", wantStatus: http.StatusNotFound},
		{name: "primeira confirmação", proposal: p1.ID, key: "key-a", wantStatus: http.StatusOK, wantProposal: p1.ID},
		{name: "repetição", proposal: p1.ID, key: "key-a", wantStatus: http.StatusOK, wantProposal: p1.ID},
		{name: "outra chave na confirmada", proposal: p1.ID, key: "key-b", wantStatus: http.StatusConflict},
		{name: "chave de outra proposta", proposal: p2.ID, key: "key-a", wantStatus: http.StatusConflict},
		{name: "chave nova em p2", proposal: p2.ID, key: "key-c", wantStatus: http.StatusOK, wantProposal: p2.ID},
	}

	// A ordem importa: cada linha depende do estado deixado pela anterior.
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodPost, srv.URL+"/proposals/"+tt.proposal+"/confirm", nil)
			if err != nil {
				t.Fatal(err)
			}
			if !tt.omitKey {
				req.Header.Set("Idempotency-Key", tt.key)
			}
			resp, err := srv.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tt.wantStatus)
			}
			if tt.wantProposal != "" {
				var body map[string]any
				if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				if body["proposal_id"] != tt.wantProposal {
					t.Fatalf("proposal_id = %v, want %s", body["proposal_id"], tt.wantProposal)
				}
			}
		})
	}

	c, err := store.GetCase(ctx, "case-1")
	if err != nil {
		t.Fatal(err)
	}
	if c.RefundCount != 2 || c.RefundedCents != 3500 {
		t.Fatalf("RefundCount = %d, RefundedCents = %d, want 2 and 3500", c.RefundCount, c.RefundedCents)
	}
}

// Duas propostas de 6000 no caso de 10000: a segunda confirmação passa do total e vira 409.
func TestConfirmEndpointRefundLimit(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	p1, err := store.ProposeRefund(ctx, "case-1", 6000)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := store.ProposeRefund(ctx, "case-1", 6000)
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(NewHandler(store))
	defer srv.Close()

	confirm := func(proposal, key string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/proposals/"+proposal+"/confirm", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Idempotency-Key", key)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { resp.Body.Close() })
		return resp
	}

	if resp := confirm(p1.ID, "key-a"); resp.StatusCode != http.StatusOK {
		t.Fatalf("primeira confirmação: status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	if resp := confirm(p2.ID, "key-b"); resp.StatusCode != http.StatusConflict {
		t.Fatalf("segunda confirmação: status = %d, want %d", resp.StatusCode, http.StatusConflict)
	}
}
