package accounts

import (
	"net/http"
	"testing"
	"time"

	ast "github.com/logicorg/ivfs/finance/common/types/accountsetuptypes"
	"github.com/logicorg/ivfs/finance/workflows/facade/accountsetup"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/logicorg/ivfs/web/api/apitest"
	"github.com/shopspring/decimal"
	"go.temporal.io/sdk/temporal"
)

// TestSetOpeningBalance checks that the form is passed to SetOpeningBalance
// for the balance in the path with its amount exact, that a removed opening
// balance returns no entry, that refusals keep their status, and that a form
// Huma rejects runs no workflow.
func TestSetOpeningBalance(t *testing.T) {
	given := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	set := ast.SetOpeningBalanceInput{LedgerAccountID: 12, Amount: decimal.RequireFromString("300.5"), At: given}

	apitest.RunCases(t, Register, map[string]apitest.Case{
		"set an opening balance": {
			Method: http.MethodPost, Path: "/api/ledger-accounts/12/opening-balance",
			Body:       `{"amount":"300.50","at":"2026-01-01T00:00:00Z"}`,
			Call:       &apitest.WorkflowCall{Workflow: accountsetup.SetOpeningBalance, Params: set, Result: ast.SetOpeningBalanceResult{JournalEntryID: ptr.Int64(500)}},
			WantStatus: http.StatusOK,
			WantBody:   `{"journalEntryId":500}`,
		},
		"at the time of the request": {
			Method: http.MethodPost, Path: "/api/ledger-accounts/12/opening-balance",
			Body: `{"amount":"10"}`,
			Call: &apitest.WorkflowCall{
				Workflow: accountsetup.SetOpeningBalance,
				Params:   ast.SetOpeningBalanceInput{LedgerAccountID: 12, Amount: decimal.NewFromInt(10)},
				Result:   ast.SetOpeningBalanceResult{JournalEntryID: ptr.Int64(500)},
			},
			WantStatus: http.StatusOK,
			WantBody:   `{"journalEntryId":500}`,
		},
		"remove it": {
			Method: http.MethodPost, Path: "/api/ledger-accounts/12/opening-balance",
			Body: `{"amount":"0","at":"2026-01-01T00:00:00Z"}`,
			Call: &apitest.WorkflowCall{
				Workflow: accountsetup.SetOpeningBalance,
				Params:   ast.SetOpeningBalanceInput{LedgerAccountID: 12, Amount: decimal.New(0, 0), At: given},
				Result:   ast.SetOpeningBalanceResult{},
			},
			WantStatus: http.StatusOK,
			WantBody:   `{}`,
		},
		"a date after a posting": {
			Method: http.MethodPost, Path: "/api/ledger-accounts/12/opening-balance",
			Body: `{"amount":"300.50","at":"2026-01-01T00:00:00Z"}`,
			Call: &apitest.WorkflowCall{
				Workflow: accountsetup.SetOpeningBalance, Params: set,
				Err: temporal.NewApplicationError(`the opening balance of "Cash" must be dated before 2025-12-01 09:00:00 UTC`, "ErrInvalidParameter"),
			},
			WantStatus: http.StatusUnprocessableEntity,
			WantBody:   apitest.Problem(http.StatusUnprocessableEntity, `the opening balance of "Cash" must be dated before 2025-12-01 09:00:00 UTC`),
		},
		"a closed balance": {
			Method: http.MethodPost, Path: "/api/ledger-accounts/12/opening-balance",
			Body: `{"amount":"300.50","at":"2026-01-01T00:00:00Z"}`,
			Call: &apitest.WorkflowCall{
				Workflow: accountsetup.SetOpeningBalance, Params: set,
				Err: temporal.NewApplicationError("resource LedgerAccount with ID: 12 is closed", "ErrResourceClosed"),
			},
			WantStatus: http.StatusConflict,
			WantBody:   apitest.Problem(http.StatusConflict, "resource LedgerAccount with ID: 12 is closed"),
		},
		"a ledger account that does not exist": {
			Method: http.MethodPost, Path: "/api/ledger-accounts/12/opening-balance",
			Body: `{"amount":"300.50","at":"2026-01-01T00:00:00Z"}`,
			Call: &apitest.WorkflowCall{
				Workflow: accountsetup.SetOpeningBalance, Params: set,
				Err: temporal.NewApplicationError("resource LedgerAccount 12 not found", "ErrNotFound"),
			},
			WantStatus: http.StatusNotFound,
			WantBody:   apitest.Problem(http.StatusNotFound, "resource LedgerAccount 12 not found"),
		},
		"no amount": {
			Method: http.MethodPost, Path: "/api/ledger-accounts/12/opening-balance", Body: `{}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
		"an invalid id": {
			Method: http.MethodPost, Path: "/api/ledger-accounts/0/opening-balance", Body: `{"amount":"1"}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
	})
}
