package accounts

import (
	"net/http"
	"testing"
	"time"

	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	journalwf "github.com/logicorg/ivfs/finance/workflows/ledger/journal"
	"github.com/logicorg/ivfs/web/api/apitest"
	"github.com/shopspring/decimal"
	"go.temporal.io/sdk/temporal"
)

// TestOpeningBalance checks that a balance's opening entry is returned with its
// amount as a decimal string, that a balance without one is a 404, and that an
// invalid id runs no workflow.
func TestOpeningBalance(t *testing.T) {
	apitest.RunCases(t, Register, map[string]apitest.Case{
		"an opening balance": {
			Method: http.MethodGet, Path: "/api/ledger-accounts/12/opening-balance",
			Call: &apitest.WorkflowCall{
				Workflow: journalwf.RetrieveOpeningBalance,
				Params:   jt.RetrieveOpeningBalanceParams{LedgerAccountID: 12},
				Result: jt.RetrieveOpeningBalanceResult{
					JournalEntryID: 500, Amount: decimal.RequireFromString("-300.5"), At: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
				},
			},
			WantStatus: http.StatusOK,
			WantBody:   `{"amount":"-300.5","at":"2026-01-01T00:00:00Z","journalEntryId":500}`,
		},
		"a balance without one": {
			Method: http.MethodGet, Path: "/api/ledger-accounts/12/opening-balance",
			Call: &apitest.WorkflowCall{
				Workflow: journalwf.RetrieveOpeningBalance,
				Params:   jt.RetrieveOpeningBalanceParams{LedgerAccountID: 12},
				Err:      temporal.NewApplicationError("resource OpeningBalance 12 not found", "ErrNotFound"),
			},
			WantStatus: http.StatusNotFound,
			WantBody:   apitest.Problem(http.StatusNotFound, "resource OpeningBalance 12 not found"),
		},
		"an invalid id": {
			Method: http.MethodGet, Path: "/api/ledger-accounts/0/opening-balance",
			WantStatus: http.StatusUnprocessableEntity,
		},
	})
}
