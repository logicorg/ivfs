package accounts

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	act "github.com/logicorg/ivfs/finance/common/types/accounttypes"
	ledgeraccountswf "github.com/logicorg/ivfs/finance/workflows/ledger/accounts"
	"github.com/logicorg/ivfs/web/api/gateway"
	"go.temporal.io/sdk/client"
)

func registerList(api huma.API, c client.Client) {
	huma.Register(api, huma.Operation{
		OperationID: "list-financial-accounts",
		Method:      http.MethodGet,
		Path:        "/api/financial-accounts",
		Summary:     "List the financial accounts, with their institutions",
		Tags:        tags,
	}, func(ctx context.Context, in *ListFinancialAccountsInput) (*ListFinancialAccountsOutput, error) {
		result, err := gateway.RunWorkflow[act.ListFinancialAccountsResult](ctx, c, ledgeraccountswf.ListFinancialAccounts,
			act.ListFinancialAccountsParams{IncludeClosed: in.IncludeClosed})
		if err != nil {
			return nil, err
		}
		out := &ListFinancialAccountsOutput{
			Body: FinancialAccountList{FinancialAccounts: make([]FinancialAccount, 0, len(result.FinancialAccounts))},
		}
		for _, account := range result.FinancialAccounts {
			summary := FinancialAccount{
				ID: account.ID, Name: account.Name, InstitutionID: account.InstitutionID, Closed: account.ClosedAt != nil,
				CoOwners: make([]AccountCoOwner, 0, len(account.CoOwners)),
			}
			for _, coOwner := range account.CoOwners {
				owner := AccountCoOwner{CounterpartyID: coOwner.CounterpartyID, Share: gateway.NewAmount(coOwner.Share)}
				if coOwner.Counterparty != nil {
					owner.Name = coOwner.Counterparty.Name
				}
				summary.CoOwners = append(summary.CoOwners, owner)
			}
			if account.Institution != nil {
				summary.InstitutionName = account.Institution.Name
				summary.InstitutionClosed = account.Institution.ClosedAt != nil
			}
			out.Body.FinancialAccounts = append(out.Body.FinancialAccounts, summary)
		}
		return out, nil
	})
}
