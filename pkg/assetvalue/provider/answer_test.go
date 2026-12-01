package provider

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	ierrors "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

func TestWriteError(t *testing.T) {
	tests := map[string]struct {
		err        error
		wantStatus int
		wantBody   string
	}{
		"not found, which ivfs reads as no value": {
			err:        ierrors.ErrNotFound{ResourceType: "Symbol", ID: "NOPE"},
			wantStatus: http.StatusNotFound,
			wantBody:   `{"title":"Not Found","status":404,"detail":"resource Symbol not found with ID: NOPE"}`,
		},
		"a wrapped not found": {
			err:        fmt.Errorf("look up: %w", ierrors.ErrNotFound{ResourceType: "Symbol", ID: "NOPE"}),
			wantStatus: http.StatusNotFound,
			wantBody:   `{"title":"Not Found","status":404,"detail":"look up: resource Symbol not found with ID: NOPE"}`,
		},
		"an invalid parameter": {
			err:        ierrors.ErrInvalidParameter{Description: "from is not a date"},
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"title":"Bad Request","status":400,"detail":"invalid parameter: from is not a date"}`,
		},
		"a missing parameter": {
			err:        ierrors.ErrMissingRequiredParameter{Parameters: []string{"to"}},
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"title":"Bad Request","status":400,"detail":"` + ierrors.ErrMissingRequiredParameter{Parameters: []string{"to"}}.Error() + `"}`,
		},
		"the upstream failing": {
			err:        fmt.Errorf("the upstream answered 500"),
			wantStatus: http.StatusBadGateway,
			wantBody:   `{"title":"Bad Gateway","status":502,"detail":"the upstream answered 500"}`,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			WriteError(rec, tt.err)
			require.Equal(t, tt.wantStatus, rec.Code)
			require.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
			require.JSONEq(t, tt.wantBody, rec.Body.String())
		})
	}
}
