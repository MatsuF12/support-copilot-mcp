package copilot

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewHandler monta as rotas HTTP: /mcp para o protocolo MCP e o endpoint de confirmação de reembolso.
func NewHandler(store *Store) http.Handler {
	mcpServer := NewMCPServer(store)
	// A spec 2026-07-28 não tem sessão, e sem Stateless o servidor responde -32022 para essa versão.
	// O estado do negócio continua no Store.
	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return mcpServer }, &mcp.StreamableHTTPOptions{Stateless: true})

	mux := http.NewServeMux()
	mux.Handle("/mcp", mcpHandler)
	mux.HandleFunc("POST /proposals/{id}/confirm", confirmProposal(store))
	return mux
}

// shortcut: no authentication on this endpoint, so any local process can confirm refunds; upgrade to operator authentication before exposing it beyond localhost or wiring a real payment provider.
func confirmProposal(store *Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
		if key == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Idempotency-Key header is required"})
			return
		}

		proposalID := r.PathValue("id")
		refund, err := store.Confirm(r.Context(), proposalID, key)
		if err != nil {
			status := http.StatusInternalServerError
			message := "internal error"
			switch {
			case errors.Is(err, ErrProposalNotFound):
				status = http.StatusNotFound
				message = err.Error()
			case errors.Is(err, ErrKeyReused), errors.Is(err, ErrAlreadyConfirmed), errors.Is(err, ErrRefundExceedsTotal):
				status = http.StatusConflict
				message = err.Error()
			default:
				// O detalhe completo fica só no log; o cliente recebe mensagem genérica.
				slog.Error("confirm failed", "proposal", proposalID, "error", err)
			}
			writeJSON(w, status, map[string]string{"error": message})
			return
		}

		slog.Info("refund confirmed", "proposal", refund.ProposalID, "case", refund.CaseID, "amount_cents", refund.AmountCents)
		writeJSON(w, http.StatusOK, refund)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write response", "error", err)
	}
}
