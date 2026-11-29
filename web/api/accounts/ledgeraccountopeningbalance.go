package accounts

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	journalwf "github.com/logicorg/ivfs/finance/workflows/ledger/journal"
	"github.com/logicorg/ivfs/web/api/gateway"
	"go.temporal.io/sdk/client"
)

func registerOpeningBalance(api huma.API, c client.Client) {
	huma.Register(api, huma.Operation{
		OperationID: "get-opening-balance",
		Method:      http.MethodGet,
		Path:        "/api/ledger-accounts/{id}/opening-balance",
		Summary:     "Get a balance's opening balance",
		Description: "A ledger account without an opening balance, or that does not exist, is a 404.",
		Tags:        tags,
		Errors:      []int{http.StatusNotFound, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *OpeningBalanceInput) (*OpeningBalanceOutput, error) {
		result, err := gateway.RunWorkflow[jt.RetrieveOpeningBalanceResult](ctx, c, journalwf.RetrieveOpeningBalance,
			jt.RetrieveOpeningBalanceParams{LedgerAccountID: in.ID})
		if err != nil {
			return nil, err
		}
		return &OpeningBalanceOutput{Body: OpeningBalance{
			Amount: gateway.NewAmount(result.Amount), At: result.At, JournalEntryID: result.JournalEntryID,
		}}, nil
	})
}
