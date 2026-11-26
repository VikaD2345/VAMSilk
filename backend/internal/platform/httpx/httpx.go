package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

// StatusError is a failure that already has an HTTP status and a message safe to show.
type StatusError struct {
	Status int
	Text   string
}

func (e *StatusError) Error() string { return e.Text }

func Fail(status int, text string) error {
	return &StatusError{Status: status, Text: text}
}

func Decode(w http.ResponseWriter, r *http.Request, value any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if json.NewDecoder(r.Body).Decode(value) != nil {
		Error(w, http.StatusBadRequest, "Некорректный JSON.")
		return false
	}
	return true
}

func JSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func Error(w http.ResponseWriter, status int, text string) {
	JSON(w, status, map[string]string{"error": text})
}

func DBHealth(ping func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := ping(r.Context()); err != nil {
			Error(w, http.StatusServiceUnavailable, "База данных недоступна.")
			return
		}
		JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

func WriteError(w http.ResponseWriter, err error) {
	var status *StatusError
	if errors.As(err, &status) {
		Error(w, status.Status, status.Text)
		return
	}
	Error(w, http.StatusInternalServerError, "Внутренняя ошибка сервера.")
}
