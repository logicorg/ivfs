package accounts

import (
	"net/http"
	"testing"
	"time"

	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	reportingwf "github.com/logicorg/ivfs/finance/workflows/ledger/reporting"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/web/api/apitest"
	"github.com/shopspring/decimal"
	"go.temporal.io/sdk/temporal"
)

// TestLedgerBalance checks that the balance keeps its exact amount, that the
// instant reaches LedgerAccountBalance, now when omitted, that an opening
// balance comes with it, and that a ledger account that does not exist is a
// 404.
func TestLedgerBalance(t *testing.T) {
	card := jt.LedgerAccountBalanceResult{
		LedgerAccountID: 101, LedgerAccountName: "Card balance", Kind: model.LedgerAccountLiability,
		CurrencyID: 2, CurrencyCode: "USD", Balance: decimal.RequireFromString("-0.01"),
	}
	cardBody := `{"ledgerAccountId":101,"ledgerAccountName":"Card balance","kind":"liability","currencyId":2,"currencyCode":"USD","balance":"-0.01","closed":false}`
	opened := card
	opened.OpeningBalance = &jt.OpeningBalance{JournalEntryID: 7, Amount: decimal.RequireFromString("250.10"), At: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	openedBody := `{"ledgerAccountId":101,"ledgerAccountName":"Card balance","kind":"liability","currencyId":2,"currencyCode":"USD","balance":"-0.01","closed":false,` +
		`"openingBalance":{"amount":"250.1","at":"2026-01-01T00:00:00Z","journalEntryId":7}}`

	apitest.RunCases(t, Register, map[string]apitest.Case{
		"the balance now": {
			Method: http.MethodGet, Path: "/api/ledger-accounts/101/balance",
			Call: &apitest.WorkflowCall{
				Workflow: reportingwf.LedgerAccountBalance,
				Params:   jt.LedgerAccountBalanceParams{LedgerAccountID: 101},
				Result:   card,
			},
			WantStatus: http.StatusOK, WantBody: cardBody,
		},
		"with an opening balance": {
			Method: http.MethodGet, Path: "/api/ledger-accounts/101/balance",
			Call: &apitest.WorkflowCall{
				Workflow: reportingwf.LedgerAccountBalance,
				Params:   jt.LedgerAccountBalanceParams{LedgerAccountID: 101},
				Result:   opened,
			},
			WantStatus: http.StatusOK, WantBody: openedBody,
		},
		"the balance at an instant": {
			Method: http.MethodGet, Path: "/api/ledger-accounts/101/balance?at=2026-01-31T23:59:59Z",
			Call: &apitest.WorkflowCall{
				Workflow: reportingwf.LedgerAccountBalance,
				Params: jt.LedgerAccountBalanceParams{
					LedgerAccountID: 101, At: time.Date(2026, 1, 31, 23, 59, 59, 0, time.UTC),
				},
				Result: card,
			},
			WantStatus: http.StatusOK, WantBody: cardBody,
		},
		"a ledger account that does not exist": {
			Method: http.MethodGet, Path: "/api/ledger-accounts/99/balance",
			Call: &apitest.WorkflowCall{
				Workflow: reportingwf.LedgerAccountBalance,
				Params:   jt.LedgerAccountBalanceParams{LedgerAccountID: 99},
				Err:      temporal.NewApplicationError("resource LedgerAccount not found with ID: 99", "ErrNotFound"),
			},
			WantStatus: http.StatusNotFound,
			WantBody:   apitest.Problem(http.StatusNotFound, "resource LedgerAccount not found with ID: 99"),
		},
		"an id that is not one": {
			Method: http.MethodGet, Path: "/api/ledger-accounts/0/balance", WantStatus: http.StatusUnprocessableEntity,
		},
	})
}
