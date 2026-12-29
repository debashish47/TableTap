package httpx

import (
	"encoding/json"
	"net/http"
)

// SuccessEnvelope matches the standard API response envelope defined in the PRD.
type SuccessEnvelope struct {
	Data any `json:"data"`
	Meta any `json:"meta,omitempty"`
}

// ErrorDetail provides safe field-level validation details without internal diagnostics.
type ErrorDetail struct {
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

// ErrorBody matches the standard API error envelope defined in the PRD.
type ErrorBody struct {
	Code    string        `json:"code"`
	Message string        `json:"message"`
	Details []ErrorDetail `json:"details"`
}

// ErrorEnvelope wraps ErrorBody for JSON serialization.
type ErrorEnvelope struct {
	Error ErrorBody `json:"error"`
}

// WriteJSON writes a structured JSON response with the given HTTP status code.
func WriteJSON(w http.ResponseWriter, status int, data any, meta any) {
	writeRawJSON(w, status, SuccessEnvelope{
		Data: data,
		Meta: meta,
	})
}

// WriteError writes a generic external error envelope without leaking internal details.
func WriteError(w http.ResponseWriter, status int, code, message string, details []ErrorDetail) {
	if details == nil {
		details = []ErrorDetail{}
	}
	writeRawJSON(w, status, ErrorEnvelope{
		Error: ErrorBody{
			Code:    code,
			Message: message,
			Details: details,
		},
	})
}

func writeRawJSON(w http.ResponseWriter, status int, payload any) {
	buf, err := json.Marshal(payload)
	if err != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":"INTERNAL_ERROR","message":"An unexpected error occurred.","details":[]}}`))
		return
	}
	buf = append(buf, '\n')
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(buf)
}
