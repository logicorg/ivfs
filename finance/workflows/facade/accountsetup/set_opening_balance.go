package accountsetup

import (
	"fmt"

	ast "github.com/logicorg/ivfs/finance/common/types/accountsetuptypes"
	act "github.com/logicorg/ivfs/finance/common/types/accounttypes"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	ledgeraccountswf "github.com/logicorg/ivfs/finance/workflows/ledger/accounts"
	journalwf "github.com/logicorg/ivfs/finance/workflows/ledger/journal"
	"github.com/logicorg/ivfs/pkg/model"
	"go.temporal.io/sdk/workflow"
)

// SetOpeningBalance sets, changes, or removes the opening balance of a balance
// that is already open (ADR 0006): the entry is posted when there is none,
// replaced in place when there is one, and deleted for zero. The date must
// come before every other posting on the balance, or it fails with
// ErrInvalidParameter. A ledger account that is not a balance, or is a
// brokerage's "Investments", fails with ErrInvalidParameter, and a closed
// one, or one in a closed account or institution, with ErrResourceClosed.
func SetOpeningBalance(ctx workflow.Context, input ast.SetOpeningBalanceInput) (*ast.SetOpeningBalanceResult, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}

	var retrieved act.RetrieveLedgerAccountResult
	err := workflow.ExecuteChildWorkflow(ctx, ledgeraccountswf.RetrieveLedgerAccount, act.RetrieveLedgerAccountParams{
		ID: input.LedgerAccountID,
	}).Get(ctx, &retrieved)
	if err != nil {
		return nil, fmt.Errorf("retrieve ledger account %d: %w", input.LedgerAccountID, err)
	}

	// A balance created before the shared accounts of its currency existed
	// would have none to book against, so it is created here as opening does.
	opening, err := ensureLedgerAccount(ctx, act.CreateLedgerAccountInput{
		CurrencyID: retrieved.LedgerAccount.CurrencyID, Name: openingBalances, Kind: model.LedgerAccountEquity,
	})
	if err != nil {
		return nil, err
	}

	at := input.At
	if at.IsZero() {
		at = workflow.Now(ctx)
	}
	var set jt.SetOpeningBalanceResult
	err = workflow.ExecuteChildWorkflow(ctx, journalwf.SetOpeningEntry, jt.SetOpeningBalanceInput{
		LedgerAccountID:  input.LedgerAccountID,
		OpeningAccountID: opening.ID,
		Amount:           input.Amount,
		At:               at,
	}).Get(ctx, &set)
	if err != nil {
		return nil, fmt.Errorf("set the opening balance of %s: %w", retrieved.LedgerAccount.Name, err)
	}
	return &ast.SetOpeningBalanceResult{JournalEntryID: set.JournalEntryID}, nil
}
