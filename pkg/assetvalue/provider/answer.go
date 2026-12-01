package provider

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	ierrors "github.com/logicorg/ivfs/internal/pkg/errors"
)

type problem struct {
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail"`
}

// WriteError answers err as a problem: a request the spec does not allow
// is 400, an asset or a pair with no value 404, and anything else the
// provider's upstream failing, which is logged.
func WriteError(w http.ResponseWriter, err error) {
	var (
		notFound ierrors.ErrNotFound
		invalid  ierrors.ErrInvalidParameter
		missing  ierrors.ErrMissingRequiredParameter
	)
	status := http.StatusBadGateway
	switch {
	case errors.As(err, &notFound):
		status = http.StatusNotFound
	case errors.As(err, &invalid), errors.As(err, &missing):
		status = http.StatusBadRequest
	default:
		log.Printf("Failed: %v", err)
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(problem{Title: http.StatusText(status), Status: status, Detail: err.Error()})
}

// WriteJSON answers body as JSON.
func WriteJSON(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}
