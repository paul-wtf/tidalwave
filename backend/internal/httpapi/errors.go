package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

type ErrorBody struct {
	Detail string `json:"detail"`
}

type ValidationErrorItem struct {
	Loc  []any  `json:"loc"`
	Msg  string `json:"msg"`
	Type string `json:"type"`
}

type ValidationErrorBody struct {
	Detail []ValidationErrorItem `json:"detail"`
}

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("encode json response", "err", err)
	}
}

func WriteError(w http.ResponseWriter, status int, detail string) {
	WriteJSON(w, status, ErrorBody{Detail: detail})
}

func WriteValidationError(w http.ResponseWriter, loc []any, msg, typ string) {
	if typ == "" {
		typ = "value_error"
	}
	WriteJSON(w, http.StatusUnprocessableEntity, ValidationErrorBody{
		Detail: []ValidationErrorItem{{Loc: loc, Msg: msg, Type: typ}},
	})
}
