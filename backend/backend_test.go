package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdminTransferSurvivesRestart(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "family.sqlite")
	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	if v, err := migrate(ctx, db, "up"); err != nil || v != schemaVersion {
		t.Fatalf("apply migration: version=%d err=%v", v, err)
	}
	handler := newRouter(&apiHandler{
		family: familyStore{db}, adminUser: "test", adminPassword: "admin-test-password", csrfToken: "csrf-test-token",
	})
	send := func(method, path string, form url.Values, signedIn bool) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if signedIn {
			request.SetBasicAuth("test", "admin-test-password")
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	if resp := send(http.MethodGet, "/admin", nil, false); resp.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous admin access: %d", resp.Code)
	}
	if resp := send(http.MethodGet, "/admin", nil, true); resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), "Миша") {
		t.Fatalf("admin listing: %d %s", resp.Code, resp.Body.String())
	}
	childForm := url.Values{"action": {"child"}, "name": {"Катя"}, "age": {"12"}}
	if resp := send(http.MethodPost, "/admin", childForm, true); resp.Code != http.StatusForbidden {
		t.Fatalf("admin form without CSRF token: %d", resp.Code)
	}
	childForm.Set("csrf", "csrf-test-token")
	if resp := send(http.MethodPost, "/admin", childForm, true); resp.Code != http.StatusSeeOther {
		t.Fatalf("add child form: %d %s", resp.Code, resp.Body.String())
	}
	store := familyStore{db}
	state, err := store.state(ctx)
	if err != nil || len(state.Children) != 2 || state.Children[1].Balance != 0 {
		t.Fatalf("state after adding child: %+v err=%v", state, err)
	}
	childID := state.Children[1].ID
	transfer := url.Values{
		"action": {"transfer"}, "csrf": {"csrf-test-token"}, "childId": {childID},
		"cardId": {"1"}, "amount": {"10.25"},
	}
	if resp := send(http.MethodPost, "/admin", transfer, true); resp.Code != http.StatusSeeOther {
		t.Fatalf("transfer form: %d %s", resp.Code, resp.Body.String())
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := migrate(ctx, db, "up"); err != nil || v != schemaVersion {
		t.Fatalf("reapply migration: version=%d err=%v", v, err)
	}
	store = familyStore{db}
	state, err = store.state(ctx)
	if err != nil || len(state.Children) != 2 || state.Children[0].Balance != 30 ||
		state.Children[1].Balance != 10.25 || state.Cards[0].Balance != 1989.75 {
		t.Fatalf("state after reopen: %+v err=%v", state, err)
	}
	history, err := store.history(ctx, childID)
	if err != nil || len(history) != 1 || history[0].ChildName != "Катя" || history[0].Amount != 10.25 {
		t.Fatalf("history after reopen: %+v err=%v", history, err)
	}
	request := httptest.NewRequest(http.MethodDelete, "/api/family/child/"+childID, nil)
	response := httptest.NewRecorder()
	newRouter(&apiHandler{family: store}).ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("remove profile: %d %s", response.Code, response.Body.String())
	}
	state, err = store.state(ctx)
	if err != nil || len(state.Children) != 1 {
		t.Fatalf("archived child still listed: %+v, %v", state.Children, err)
	}
	history, err = store.history(ctx, childID)
	if err != nil || len(history) != 1 {
		t.Fatalf("archived child's history: %+v, %v", history, err)
	}
	if v, err := migrate(ctx, db, "down"); err != nil || v != schemaVersion-1 {
		t.Fatalf("rollback: version=%d err=%v", v, err)
	}
	if v, err := migrate(ctx, db, "up"); err != nil || v != schemaVersion {
		t.Fatalf("apply after rollback: version=%d err=%v", v, err)
	}
}

func TestTransferAndApprovalValidation(t *testing.T) {
	ctx := context.Background()
	db, err := openDB(filepath.Join(t.TempDir(), "api.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := migrate(ctx, db, "up"); err != nil {
		t.Fatal(err)
	}
	h := newRouter(&apiHandler{family: familyStore{db}, childToken: "test-child", parentToken: "test-parent"})
	post := func(path, body, token string, want int) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, "/api/family/"+path, strings.NewReader(body))
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		h.ServeHTTP(response, request)
		if response.Code != want {
			t.Fatalf("POST %s: got %d, want %d, body %s", path, response.Code, want, response.Body.String())
		}
		return response
	}
	post("card", "null", "", 400)
	post("card", "{\"design\":\"glass\"}", "", 201)
	post("transfer", "{\"amount\":0.001}", "", 400)
	post("transfer", "{\"amount\":3000}", "", 422)
	post("transfer", "{\"amount\":10,\"childId\":\"missing\"}", "", 404)
	post("request", "{\"amount\":5.10}", "", 401)
	post("request", "{\"amount\":5.10}", "test-child", 201)
	post("request/approve", "{\"id\":\"1\"}", "test-parent", 200)
	post("request/approve", "{\"id\":\"1\"}", "test-parent", 409)
	store := familyStore{db}
	state, err := store.state(ctx)
	if err != nil || state.ParentBalance != 1994.9 || state.ChildBalance != 35.1 || len(state.Cards) != 2 {
		t.Fatalf("unexpected balances after one approval: %+v err=%v", state, err)
	}
	history, err := store.history(ctx, defaultChildID)
	if err != nil || len(history) != 1 || history[0].Amount != 5.10 {
		t.Fatalf("unexpected history: %+v err=%v", history, err)
	}
}
