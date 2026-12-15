package handler

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/anand/itmo-shop/internal/model"
	"github.com/anand/itmo-shop/internal/service"
	"github.com/anand/itmo-shop/internal/storage"
)

//go:embed index.html
var indexHTML []byte

var intToken = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)

// Handler serves the shop UI and /api contract. Tokens are public course fixtures.
type Handler struct {
	svc  *service.Service
	repo *storage.DB
}

func New(svc *service.Service, repo *storage.DB) *Handler {
	return &Handler{svc: svc, repo: repo}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("panic: %v", rec)
			writeJSON(w, http.StatusInternalServerError, model.ErrorBody{Code: "INTERNAL", Message: "Внутренняя ошибка"})
		}
	}()

	path, method := r.URL.Path, r.Method
	if path == "/" && method == http.MethodGet {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(indexHTML)
		return
	}
	if path == "/api/health" && method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]string{"status": "UP", "version": model.AppVersion})
		return
	}
	if path != "/api/orders" && !strings.HasPrefix(path, "/api/orders/") {
		writeProblem(w, &service.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Маршрут не найден"})
		return
	}
	owner, err := userFrom(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	if path == "/api/orders" {
		switch method {
		case http.MethodGet:
			orders, err := h.repo.List(owner)
			if err != nil {
				writeErr(w, err)
				return
			}
			writeJSON(w, http.StatusOK, orders)
		case http.MethodPost:
			h.create(w, r, owner)
		default:
			writeProblem(w, &service.Problem{Status: http.StatusMethodNotAllowed, Code: "METHOD_NOT_ALLOWED", Message: "Метод не поддерживается"})
		}
		return
	}
	bits := strings.Split(path, "/")
	if len(bits) == 4 && method == http.MethodGet {
		order, err := h.svc.Read(owner, bits[3])
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, order)
		return
	}
	if len(bits) == 5 && bits[4] == "cancel" && method == http.MethodPost {
		order, err := h.svc.Cancel(owner, bits[3])
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, order)
		return
	}
	writeProblem(w, &service.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Маршрут не найден"})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request, owner string) {
	data, err := io.ReadAll(io.LimitReader(r.Body, 16385))
	if err != nil {
		writeErr(w, err)
		return
	}
	if len(data) > 16384 {
		writeProblem(w, &service.Problem{Status: http.StatusRequestEntityTooLarge, Code: "TOO_LARGE", Message: "Слишком большой запрос"})
		return
	}
	title, quantity, err := parseCreate(data)
	if err != nil {
		writeErr(w, err)
		return
	}
	order, err := h.svc.Create(owner, title, &quantity)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, order)
}

func userFrom(r *http.Request) (string, error) {
	switch r.Header.Get("Authorization") {
	case "Bearer student-alice":
		return "alice", nil
	case "Bearer student-bob":
		return "bob", nil
	default:
		return "", &service.Problem{Status: http.StatusUnauthorized, Code: "UNAUTHORIZED", Message: "Выберите учебного пользователя"}
	}
}

func parseCreate(data []byte) (string, int, error) {
	bad := &service.ValidationError{Message: "Ожидается JSON: title — строка, quantity — целое число"}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var raw map[string]json.RawMessage
	if err := dec.Decode(&raw); err != nil || raw == nil {
		return "", 0, bad
	}
	var trailing json.RawMessage
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return "", 0, bad
	}
	titleRaw, ok := raw["title"]
	if !ok || !jsonString(titleRaw) {
		return "", 0, bad
	}
	var title string
	if err := json.Unmarshal(titleRaw, &title); err != nil {
		return "", 0, bad
	}
	qtyRaw, ok := raw["quantity"]
	if !ok || !jsonInt(qtyRaw) {
		return "", 0, bad
	}
	n, err := strconv.ParseInt(string(bytes.TrimSpace(qtyRaw)), 10, 32)
	if err != nil {
		return "", 0, bad
	}
	return title, int(n), nil
}

func jsonString(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) >= 2 && raw[0] == '"'
}

func jsonInt(raw json.RawMessage) bool {
	return intToken.Match(bytes.TrimSpace(raw))
}

func writeErr(w http.ResponseWriter, err error) {
	var problem *service.Problem
	if errors.As(err, &problem) {
		writeProblem(w, problem)
		return
	}
	var validation *service.ValidationError
	if errors.As(err, &validation) {
		writeJSON(w, http.StatusBadRequest, model.ErrorBody{Code: "VALIDATION", Message: validation.Error()})
		return
	}
	log.Printf("internal: %v", err)
	writeJSON(w, http.StatusInternalServerError, model.ErrorBody{Code: "INTERNAL", Message: "Внутренняя ошибка"})
}

func writeProblem(w http.ResponseWriter, problem *service.Problem) {
	writeJSON(w, problem.Status, model.ErrorBody{Code: problem.Code, Message: problem.Message})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		log.Printf("encode: %v", err)
		http.Error(w, "Внутренняя ошибка", http.StatusInternalServerError)
		return
	}
	body := bytes.TrimRight(buf.Bytes(), "\n")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
