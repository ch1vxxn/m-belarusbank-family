package main

import (
	"bytes"
	"embed"
	"html/template"
	"net/http"
	"strconv"
)

//go:embed templates/admin.html
var adminFiles embed.FS

var adminTemplate = template.Must(template.ParseFS(adminFiles, "templates/admin.html"))

func (h *apiHandler) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
		if h.adminPassword == "" {
			http.Error(w, "Задайте FAMILY_ADMIN_PASSWORD и перезапустите сервер", http.StatusServiceUnavailable)
			return
		}
		user, password, ok := r.BasicAuth()
		userOK, passwordOK := sameSecret(user, h.adminUser), sameSecret(password, h.adminPassword)
		if !ok || !userOK || !passwordOK {
			w.Header().Set("WWW-Authenticate", "Basic realm=\"Family admin\", charset=\"UTF-8\"")
			http.Error(w, "Войдите как администратор", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

type adminPage struct {
	State               StateResponse
	Transfers           []Transfer
	CSRF, Notice, Error string
}

func (h *apiHandler) renderAdmin(w http.ResponseWriter, r *http.Request) {
	h.showAdmin(w, r, http.StatusOK, "")
}

func (h *apiHandler) showAdmin(w http.ResponseWriter, r *http.Request, status int, message string) {
	state, err := h.family.state(r.Context())
	if err != nil {
		code, msg := problem(err)
		http.Error(w, msg, code)
		return
	}
	transfers, err := h.family.history(r.Context(), "")
	if err != nil {
		code, msg := problem(err)
		http.Error(w, msg, code)
		return
	}
	notices := map[string]string{
		"child":    "Профиль ребёнка создан",
		"card":     "Карта создана",
		"transfer": "Перевод записан в историю",
	}
	data := adminPage{
		State: state, Transfers: transfers, CSRF: h.csrfToken,
		Notice: notices[r.URL.Query().Get("saved")], Error: message,
	}
	var body bytes.Buffer
	if err := adminTemplate.Execute(&body, data); err != nil {
		code, msg := problem(err)
		http.Error(w, msg, code)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body.Bytes())
}

func (h *apiHandler) submitAdmin(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		h.showAdmin(w, r, http.StatusBadRequest, errInvalid.Error())
		return
	}
	if !sameSecret(r.PostForm.Get("csrf"), h.csrfToken) {
		http.Error(w, "Откройте админку снова и повторите действие", http.StatusForbidden)
		return
	}

	action := r.PostForm.Get("action")
	var err error
	switch action {
	case "child":
		age, parseErr := strconv.Atoi(r.PostForm.Get("age"))
		if parseErr != nil {
			err = errInvalid
			break
		}
		_, err = h.family.addChild(r.Context(), Child{Name: r.PostForm.Get("name"), Age: age})
	case "card":
		_, err = h.family.addCard(r.Context(), r.PostForm.Get("design"))
	case "transfer":
		cardID, cardErr := strconv.ParseInt(r.PostForm.Get("cardId"), 10, 64)
		amount, amountErr := strconv.ParseFloat(r.PostForm.Get("amount"), 64)
		childID := r.PostForm.Get("childId")
		if cardErr != nil || amountErr != nil || cardID <= 0 || childID == "" {
			err = errInvalid
			break
		}
		_, err = h.family.transfer(r.Context(), TransferInput{CardID: cardID, ChildID: childID, Amount: amount})
	default:
		err = errInvalid
	}
	if err != nil {
		code, message := problem(err)
		h.showAdmin(w, r, code, message)
		return
	}
	http.Redirect(w, r, "/admin?saved="+action, http.StatusSeeOther)
}
