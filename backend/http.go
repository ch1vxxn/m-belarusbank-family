package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
)

type apiHandler struct {
	family                                    familyStore
	apiToken, childToken, parentToken, origin string
	adminUser, adminPassword, csrfToken       string
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("write JSON: %v", err)
	}
}

func problem(err error) (int, string) {
	switch {
	case errors.Is(err, errInvalid):
		return http.StatusBadRequest, errInvalid.Error()
	case errors.Is(err, errNotFound):
		return http.StatusNotFound, errNotFound.Error()
	case errors.Is(err, errNoFunds):
		return http.StatusUnprocessableEntity, errNoFunds.Error()
	case errors.Is(err, errResolved), errors.Is(err, errInactive):
		return http.StatusConflict, err.Error()
	default:
		log.Printf("request failed: %v", err)
		return http.StatusInternalServerError, "Ошибка сервера"
	}
}

func reply(w http.ResponseWriter, status int, body any, err error) {
	if err != nil {
		code, message := problem(err)
		writeJSON(w, code, map[string]string{"error": message})
		return
	}
	writeJSON(w, status, body)
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any, allowEmpty bool) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	decoder := json.NewDecoder(r.Body)
	var raw json.RawMessage
	err := decoder.Decode(&raw)
	if allowEmpty && errors.Is(err, io.EOF) {
		return true
	}
	if err == nil && len(raw) > 0 && raw[0] == '{' && decoder.Decode(new(any)) == io.EOF && json.Unmarshal(raw, dst) == nil {
		return true
	}
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Ожидается один объект JSON"})
	return false
}

func requireBearer(token string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		supplied, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if token == "" || !ok || !sameSecret(supplied, token) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Требуется авторизация"})
			return
		}
		next(w, r)
	}
}

func (h *apiHandler) handleState(w http.ResponseWriter, r *http.Request) {
	data, err := h.family.state(r.Context())
	reply(w, http.StatusOK, data, err)
}

func (h *apiHandler) handleAddCard(w http.ResponseWriter, r *http.Request) {
	var input Card
	if readJSON(w, r, &input, false) {
		card, err := h.family.addCard(r.Context(), input.Design)
		reply(w, http.StatusCreated, card, err)
	}
}

func (h *apiHandler) handleAddChild(w http.ResponseWriter, r *http.Request) {
	var input Child
	if readJSON(w, r, &input, false) {
		child, err := h.family.addChild(r.Context(), input)
		reply(w, http.StatusCreated, child, err)
	}
}

func (h *apiHandler) handleTransfer(w http.ResponseWriter, r *http.Request) {
	var input TransferInput
	if readJSON(w, r, &input, false) {
		result, err := h.family.transfer(r.Context(), input)
		reply(w, http.StatusOK, result, err)
	}
}

func (h *apiHandler) handleHistory(w http.ResponseWriter, r *http.Request) {
	transfers, err := h.family.history(r.Context(), r.URL.Query().Get("childId"))
	reply(w, http.StatusOK, transfers, err)
}

func (h *apiHandler) handleCreateRequest(w http.ResponseWriter, r *http.Request) {
	var input MoneyRequest
	if readJSON(w, r, &input, false) {
		req, err := h.family.createRequest(r.Context(), input)
		reply(w, http.StatusCreated, req, err)
	}
}

func (h *apiHandler) handleApproveRequest(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ID     string
		CardID int64
	}
	if readJSON(w, r, &input, true) {
		req, err := h.family.approveRequest(r.Context(), input.ID, input.CardID)
		reply(w, http.StatusOK, req, err)
	}
}

func (h *apiHandler) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		if origin := r.Header.Get("Origin"); origin == h.origin && origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func newRouter(h *apiHandler) http.Handler {
	api := http.NewServeMux()
	register := func(route string, handler http.HandlerFunc) {
		if h.apiToken != "" {
			handler = requireBearer(h.apiToken, handler)
		}
		api.HandleFunc(route, handler)
	}
	register("GET /api/family/state", h.handleState)
	register("POST /api/family/card", h.handleAddCard)
	register("POST /api/family/child", h.handleAddChild)
	register("DELETE /api/family/child/{id}", func(w http.ResponseWriter, r *http.Request) {
		err := h.family.archiveChild(r.Context(), r.PathValue("id"))
		reply(w, http.StatusOK, map[string]bool{"removed": true}, err)
	})
	register("POST /api/family/transfer", h.handleTransfer)
	register("GET /api/family/transfers", h.handleHistory)
	api.HandleFunc("POST /api/family/request", requireBearer(h.childToken, h.handleCreateRequest))
	api.HandleFunc("POST /api/family/request/approve", requireBearer(h.parentToken, h.handleApproveRequest))

	mux := http.NewServeMux()
	mux.Handle("/api/", h.cors(api))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /admin", h.requireAdmin(h.renderAdmin))
	mux.HandleFunc("POST /admin", h.requireAdmin(h.submitAdmin))
	return mux
}
