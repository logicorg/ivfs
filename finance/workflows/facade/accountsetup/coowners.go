package accountsetup

import (
	"fmt"

	ast "github.com/logicorg/ivfs/finance/common/types/accountsetuptypes"
	cot "github.com/logicorg/ivfs/finance/common/types/coownertypes"
	cpt "github.com/logicorg/ivfs/finance/common/types/counterpartytypes"
	ledgercoownerswf "github.com/logicorg/ivfs/finance/workflows/ledger/coowners"
	counterpartieswf "github.com/logicorg/ivfs/finance/workflows/ledger/counterparties"
	"github.com/logicorg/ivfs/pkg/model"
	"go.temporal.io/sdk/workflow"
)

// shareBalancePrefix starts the name of a co-owner's share balance, which
// holds what a joint account owes them.
const shareBalancePrefix = "Share: "

// createCoOwners makes the account joint with the co-owners given, creating
// the counterparties none of which has their name yet. An account that is
// already joint keeps its co-owners, which are returned.
func createCoOwners(ctx workflow.Context, accountID int64, given []ast.CoOwner) ([]model.FinancialAccountCoOwner, error) {
	input := cot.CreateCoOwnersInput{FinancialAccountID: accountID, CoOwners: make([]cot.CoOwner, 0, len(given))}
	for _, coOwner := range given {
		var counterparty cpt.CreateCounterpartyResult
		err := workflow.ExecuteChildWorkflow(ctx, counterpartieswf.CreateCounterparty, cpt.CreateCounterpartyInput{Name: coOwner.Name}).
			Get(ctx, &counterparty)
		if err != nil {
			return nil, fmt.Errorf("counterparty %q: %w", coOwner.Name, err)
		}
		input.CoOwners = append(input.CoOwners, cot.CoOwner{CounterpartyID: counterparty.CounterpartyID, Share: coOwner.Share})
	}

	var created cot.CreateCoOwnersResult
	if err := workflow.ExecuteChildWorkflow(ctx, ledgercoownerswf.CreateCoOwners, input).Get(ctx, &created); err != nil {
		return nil, fmt.Errorf("make financial account %d joint: %w", accountID, err)
	}
	return created.CoOwners, nil
}

// listCoOwners returns the co-owners of the account, none when it is not
// joint.
func listCoOwners(ctx workflow.Context, accountID int64) ([]model.FinancialAccountCoOwner, error) {
	var listed cot.ListCoOwnersResult
	err := workflow.ExecuteChildWorkflow(ctx, ledgercoownerswf.ListCoOwners, cot.ListCoOwnersParams{FinancialAccountID: accountID}).
		Get(ctx, &listed)
	if err != nil {
		return nil, fmt.Errorf("list the co-owners of financial account %d: %w", accountID, err)
	}
	return listed.CoOwners, nil
}

// shareBalances are the share balances the co-owners get in each currency of
// the account.
func shareBalances(coOwners []model.FinancialAccountCoOwner) []balanceSpec {
	specs := make([]balanceSpec, len(coOwners))
	for i, coOwner := range coOwners {
		specs[i] = balanceSpec{shareBalancePrefix + coOwner.Counterparty.Name, model.LedgerAccountLiability}
	}
	return specs
}
