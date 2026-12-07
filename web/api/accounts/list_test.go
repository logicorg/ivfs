package accounts

import (
	act "github.com/logicorg/ivfs/finance/common/types/accounttypes"
	ledgeraccountswf "github.com/logicorg/ivfs/finance/workflows/ledger/accounts"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/web/api/apitest"
	"github.com/shopspring/decimal"
	"net/http"
	"testing"
	"time"
)

// TestList checks that financial accounts are listed with their
// institution's name, closed state and co-owners, and that the closed filter reaches
// ListFinancialAccounts.
func TestList(t *testing.T) {
	closedAt := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	revolut := &model.Institution{ID: 1, Name: "Revolut"}
	personal := model.FinancialAccount{ID: 10, InstitutionID: 1, Name: "Revolut Personal", Institution: revolut}
	old := model.FinancialAccount{ID: 11, InstitutionID: 1, Name: "Revolut Old", Institution: revolut, ClosedAt: &closedAt}
	joint := model.FinancialAccount{ID: 12, InstitutionID: 1, Name: "Revolut Joint", Institution: revolut, CoOwners: []model.FinancialAccountCoOwner{
		{FinancialAccountID: 12, CounterpartyID: 4, Share: decimal.RequireFromString("0.3"), Counterparty: &model.Counterparty{ID: 4, Name: "Anna"}},
		{FinancialAccountID: 12, CounterpartyID: 3, Share: decimal.RequireFromString("0.2"), Counterparty: &model.Counterparty{ID: 3, Name: "Ben"}},
	}}

	apitest.RunCases(t, Register, map[string]apitest.Case{
		"list the open accounts": {
			Method: http.MethodGet, Path: "/api/financial-accounts",
			Call: &apitest.WorkflowCall{
				Workflow: ledgeraccountswf.ListFinancialAccounts, Params: act.ListFinancialAccountsParams{},
				Result: act.ListFinancialAccountsResult{FinancialAccounts: []model.FinancialAccount{personal}},
			},
			WantStatus: http.StatusOK,
			WantBody: `{"financialAccounts":[` +
				`{"id":10,"name":"Revolut Personal","institutionId":1,"institutionName":"Revolut","institutionClosed":false,"closed":false,"coOwners":[]}]}`,
		},
		"list the closed accounts too": {
			Method: http.MethodGet, Path: "/api/financial-accounts?includeClosed=true",
			Call: &apitest.WorkflowCall{
				Workflow: ledgeraccountswf.ListFinancialAccounts, Params: act.ListFinancialAccountsParams{IncludeClosed: true},
				Result: act.ListFinancialAccountsResult{FinancialAccounts: []model.FinancialAccount{personal, old}},
			},
			WantStatus: http.StatusOK,
			WantBody: `{"financialAccounts":[` +
				`{"id":10,"name":"Revolut Personal","institutionId":1,"institutionName":"Revolut","institutionClosed":false,"closed":false,"coOwners":[]},` +
				`{"id":11,"name":"Revolut Old","institutionId":1,"institutionName":"Revolut","institutionClosed":false,"closed":true,"coOwners":[]}]}`,
		},
		"list a joint account with its co-owners": {
			Method: http.MethodGet, Path: "/api/financial-accounts",
			Call: &apitest.WorkflowCall{
				Workflow: ledgeraccountswf.ListFinancialAccounts, Params: act.ListFinancialAccountsParams{},
				Result: act.ListFinancialAccountsResult{FinancialAccounts: []model.FinancialAccount{joint}},
			},
			WantStatus: http.StatusOK,
			WantBody: `{"financialAccounts":[` +
				`{"id":12,"name":"Revolut Joint","institutionId":1,"institutionName":"Revolut","institutionClosed":false,"closed":false,` +
				`"coOwners":[{"counterpartyId":4,"name":"Anna","share":"0.3"},{"counterpartyId":3,"name":"Ben","share":"0.2"}]}]}`,
		},
		"list no accounts": {
			Method: http.MethodGet, Path: "/api/financial-accounts",
			Call: &apitest.WorkflowCall{
				Workflow: ledgeraccountswf.ListFinancialAccounts, Params: act.ListFinancialAccountsParams{},
				Result: act.ListFinancialAccountsResult{},
			},
			WantStatus: http.StatusOK, WantBody: `{"financialAccounts":[]}`,
		},
	})
}
