package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"html/template"
	"log/slog"
	"net/http"

	"github.com/0xMoonrise/gochive/internal/config"
)

func render(w http.ResponseWriter, tmpl *template.Template, name string, status int, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := tmpl.ExecuteTemplate(w, name, data); err != nil {
		slog.Error("template render failed", "template", name, "error", err)
	}
}

func JSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		slog.Error("failed to encode json response", "error", err)
	}
}

func Error(w http.ResponseWriter, status int, msg string) {
	JSON(w, status, map[string]string{"status": msg})
}

func DecodeJSON[T any](w http.ResponseWriter, r *http.Request, maxBytes int64) (T, error) {
	var v T
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	err := dec.Decode(&v)
	return v, err
}

// pageCount returns at least one page, so an empty list is still a valid page.
func pageCount(elements int) int {
	return max(1, (elements+config.PAGE_SIZE-1)/config.PAGE_SIZE)
}

// lookupError answers a failed query for a single file.
func lookupError(w http.ResponseWriter, err error, id int) {
	if errors.Is(err, sql.ErrNoRows) {
		Error(w, http.StatusNotFound, "Not found")
		return
	}
	slog.Error("cannot fetch the file from database", "error", err, "id", id)
	Error(w, http.StatusInternalServerError, "something went wrong")
}
