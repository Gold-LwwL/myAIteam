// Package dto defines the unified HTTP response structures for Project Center.
package dto

import (
	"encoding/json"
	"net/http"
)

// Error is a single error field returned by every failed API response.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ErrorResponse is the unified error response envelope.
type ErrorResponse struct {
	Success bool     `json:"success"`
	Error   Error    `json:"error"`
}

// WriteJSON writes body as JSON with the given status code.
func WriteJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// WriteError writes the unified error envelope with the given code and message.
func WriteError(w http.ResponseWriter, status int, code, message string) {
	WriteJSON(w, status, ErrorResponse{
		Success: false,
		Error:   Error{Code: code, Message: message},
	})
}
