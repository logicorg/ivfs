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

func registerSetOpeningBalance(api huma.API, c client.Client) {
	huma.Register(api, huma.Operation{
		OperationID: "set-opening-balance",
		Method:      http.MethodPost,
		Path:        "/api/ledger-accounts/{id}/opening-balance",
		Summary:     "Set or change a balance's opening balance",
		Description: "Posts the opening entry, or changes the one there in place; zero removes it. " +
			"The date must come before every other posting on the balance. " +
			"Only an asset or liability of a financial account, other than a brokerage's Investments, has one, " +
			"and a closed balance, account, or institution cannot change it.",
		Tags:   tags,
		Errors: []int{http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusConflict},
	}, func(ctx context.Context, in *SetOpeningBalanceInput) (*SetOpeningBalanceOutput, error) {
		result, err := gateway.RunWorkflow[jt.SetOpeningBalanceResult](ctx, c, journalwf.SetOpeningBalance, jt.SetOpeningBalanceInput{
			LedgerAccountID: in.ID, Amount: in.Body.Amount.Decimal, At: in.Body.At,
		})
		if err != nil {
			return nil, err
		}
		return &SetOpeningBalanceOutput{Body: SetOpeningBalance{JournalEntryID: result.JournalEntryID}}, nil
	})
}
