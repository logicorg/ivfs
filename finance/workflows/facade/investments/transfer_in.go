package investments

import (
	"fmt"

	act "github.com/logicorg/ivfs/finance/common/types/accounttypes"
	it "github.com/logicorg/ivfs/finance/common/types/investmenttypes"
	lt "github.com/logicorg/ivfs/finance/common/types/ledgertypes"
	pft "github.com/logicorg/ivfs/finance/common/types/portfoliotypes"
	ledgeraccountswf "github.com/logicorg/ivfs/finance/workflows/ledger/accounts"
	portfoliowf "github.com/logicorg/ivfs/finance/workflows/ledger/portfolio"
	internalerrors "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
	"go.temporal.io/sdk/workflow"
)

// recordTransferIn records units that arrive from outside IVFS. A known cost
// is booked on the account's "Investments" against the source's equity
// account, so it needs the brokerage balances in its currency. Units of an
// unknown cost move no money, so they are only a movement, and need an
// "Investments" balance in any currency, so that they can be sold. The two
// shapes keep their key in different places, the entry and the movement, so
// one key sent with a cost and then without records twice.
func recordTransferIn(ctx workflow.Context, in *it.TransferInInput) (*it.TradeResult, error) {
	if !in.HasCost() {
		if err := requireInvestments(ctx, in.FinancialAccountID); err != nil {
			return nil, err
		}
		return registerMovement(ctx, buildTransferInMovement(in))
	}

	b, err := retrieveBrokerage(ctx, in.FinancialAccountID, in.CurrencyCode)
	if err != nil {
		return nil, err
	}
	equity, err := ensureEquityAccount(ctx, in.Source, b.currency.ID)
	if err != nil {
		return nil, err
	}
	return register(ctx, buildTransferIn(in, b, equity))
}

// requireInvestments fails unless the financial account has an "Investments"
// balance, closed or not, in some currency. Units elsewhere could not be sold,
// as a sale is booked on one.
func requireInvestments(ctx workflow.Context, financialAccountID int64) error {
	var listed act.ListLedgerAccountsResult
	err := workflow.ExecuteChildWorkflow(ctx, ledgeraccountswf.ListLedgerAccounts, act.ListLedgerAccountsParams{
		FinancialAccountID: &financialAccountID,
		NameContains:       investmentsBalance,
		Kinds:              []model.LedgerAccountKind{model.LedgerAccountAsset},
		IncludeClosed:      true,
	}).Get(ctx, &listed)
	if err != nil {
		return fmt.Errorf("list the balances of financial account %d: %w", financialAccountID, err)
	}
	for _, account := range listed.LedgerAccounts {
		if account.IsBrokerageInvestments() {
			return nil
		}
	}
	return internalerrors.ErrInvalidParameter{
		Description: fmt.Sprintf("financial account %d has no %q balance to hold units: transfer them into a brokerage account", financialAccountID, investmentsBalance),
	}
}

// equityAccountNames names the equity account each source is booked against.
var equityAccountNames = map[it.TransferInSource]string{
	it.TransferInOpening:      lt.OpeningBalancesAccountName,
	it.TransferInContribution: lt.ContributionsAccountName,
}

// ensureEquityAccount returns the id of the equity account of the source in
// the currency, creating it when the currency's accounts were set up before
// it existed, as "Contributions" may be.
func ensureEquityAccount(ctx workflow.Context, source it.TransferInSource, currencyID int64) (int64, error) {
	name := equityAccountNames[source]
	var created act.CreateLedgerAccountResult
	err := workflow.ExecuteChildWorkflow(ctx, ledgeraccountswf.CreateLedgerAccount, act.CreateLedgerAccountInput{
		CurrencyID: currencyID, Name: name, Kind: model.LedgerAccountEquity,
	}).Get(ctx, &created)
	if err != nil {
		return 0, fmt.Errorf("ensure the %s account of currency %d: %w", name, currencyID, err)
	}
	return created.LedgerAccountID, nil
}

// buildTransferIn is units of a known cost arriving from outside IVFS: the
// source's equity account is credited and "Investments" debited with the cost,
// and the units are added at that cost.
func buildTransferIn(in *it.TransferInInput, b *brokerage, equity int64) trade {
	return trade{
		kind:               string(it.KindTransferIn),
		movementKind:       model.PositionMovementTransferIn,
		idempotencyKey:     in.IdempotencyKey,
		financialAccountID: in.FinancialAccountID,
		assetID:            in.AssetID,
		from:               equity,
		to:                 b.investments,
		amount:             in.Amount,
		unitsDelta:         in.Units,
		costBasis:          &in.Amount,
		currencyID:         b.currency.ID,
		occurredAt:         in.OccurredAt,
		description:        in.Description,
		tagIDs:             in.TagIDs,
	}
}

// buildTransferInMovement is units of an unknown cost arriving from outside
// IVFS: one leg that adds them, with no basis. Its key is prefixed as the
// entry's of a known cost is, so neither shape takes another kind's key.
func buildTransferInMovement(in *it.TransferInInput) pft.RegisterPositionMovementInput {
	input := pft.RegisterPositionMovementInput{
		IdempotencyKey: string(it.KindTransferIn) + ":" + in.IdempotencyKey,
		Kind:           model.PositionMovementTransferIn,
		AssetID:        in.AssetID,
		OccurredAt:     in.OccurredAt,
		Legs:           []pft.PositionMovementLeg{{FinancialAccountID: in.FinancialAccountID, UnitsDelta: in.Units}},
	}
	if in.Description != "" {
		input.Description = &in.Description
	}
	return input
}

// registerMovement writes the movement of a transfer in that has no entry. A closed account or an
// unknown asset fails here, inside its transaction.
func registerMovement(ctx workflow.Context, input pft.RegisterPositionMovementInput) (*it.TradeResult, error) {
	var result pft.RegisterPositionMovementResult
	if err := workflow.ExecuteChildWorkflow(ctx, portfoliowf.RegisterPositionMovement, input).Get(ctx, &result); err != nil {
		return nil, fmt.Errorf("register %s: %w", it.KindTransferIn, err)
	}
	return &it.TradeResult{PositionMovementID: result.PositionMovementIDs[0], Warnings: result.Warnings}, nil
}
