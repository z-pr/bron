// Package handler
package handler

import (
	"encoding/json/v2"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
)

const maxBodyBytes = 1 << 20

type errorBody struct {
	Code      string       `json:"code"`
	Message   string       `json:"message"`
	RequestID string       `json:"request_id,omitempty"`
	Fields    []FieldError `json:"fields,omitempty"`
}

type envelope struct {
	Error *errorBody `json:"error,omitempty"`
}

func writeJSON(w http.ResponseWriter, r *http.Request, data any) {
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("X-Request-Id", middleware.GetReqID(r.Context()))
	w.WriteHeader(http.StatusOK)

	if data == nil {
		return
	}

	if err := json.MarshalWrite(w, data); err != nil {
		slog.Error("response write failed",
			"err", err, "request_id", middleware.GetReqID(r.Context()))
	}
}

func writeNoContent(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Request-Id", middleware.GetReqID(r.Context()))
	w.WriteHeader(http.StatusNoContent)
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	e := translate(err)

	if e.Kind == Internal {
		slog.Error("request failed",
			"err", err,
			"code", e.Code,
			"path", r.URL.Path,
			"request_id", middleware.GetReqID(r.Context()))
	}

	body := &errorBody{
		Code:      e.Code,
		Message:   e.Message,
		Fields:    e.Fields,
		RequestID: middleware.GetReqID(r.Context()),
	}

	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("X-Request-Id", body.RequestID)
	w.WriteHeader(e.Kind.status())

	if werr := json.MarshalWrite(w, envelope{Error: body}); werr != nil {
		slog.Error("error response write failed", "err", werr)
	}
}
