package investments

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	it "github.com/logicorg/ivfs/finance/common/types/investmenttypes"
	investmentswf "github.com/logicorg/ivfs/finance/workflows/facade/investments"
	"github.com/logicorg/ivfs/web/api/gateway"
	"go.temporal.io/sdk/client"
)

func registerTransferIn(api huma.API, c client.Client) {
	huma.Register(api, huma.Operation{
		OperationID: "transfer-in-asset",
		Method:      http.MethodPost,
		Path:        "/api/investments/transfers-in",
		Summary:     "Record units of an asset that arrive in a brokerage account from outside IVFS",
		Description: "With an amount, Investments is debited with it and Opening balances or Contributions, by source, " +
			"credited, and the units are added at that cost. Without one, only the units are added, with no cost basis " +
			"and no journal entry. A transfer in is not updated: delete it and record it again. A repeated idempotency " +
			"key returns the transfer in first recorded with it, recording nothing, if both have an amount or neither has.",
		Tags:   tags,
		Errors: []int{http.StatusUnprocessableEntity, http.StatusNotFound, http.StatusConflict},
	}, func(ctx context.Context, in *TransferInAssetInput) (*RecordTransferInOutput, error) {
		result, err := gateway.RunWorkflow[it.TradeResult](ctx, c, investmentswf.RecordInvestment, it.RecordInvestmentInput{
			Kind: it.KindTransferIn,
			TransferIn: &it.TransferInInput{
				IdempotencyKey:     in.Body.IdempotencyKey,
				FinancialAccountID: in.Body.FinancialAccountID,
				AssetID:            in.Body.AssetID,
				Units:              in.Body.Units.Decimal,
				Amount:             in.Body.Amount.Decimal,
				CurrencyCode:       in.Body.CurrencyCode,
				Source:             it.TransferInSource(in.Body.Source),
				OccurredAt:         in.Body.OccurredAt,
				Description:        in.Body.Description,
				TagIDs:             in.Body.TagIDs,
			},
		})
		if err != nil {
			return nil, err
		}
		return &RecordTransferInOutput{Body: RecordedTransferIn{
			JournalEntryID:     result.JournalEntryID,
			PositionMovementID: result.PositionMovementID,
			Warnings:           gateway.NewNegativeHoldings(result.Warnings),
		}}, nil
	})
}
