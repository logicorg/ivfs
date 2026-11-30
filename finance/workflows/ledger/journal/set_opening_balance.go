package journal

import (
	"fmt"

	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	"github.com/logicorg/ivfs/finance/workflows"
	"go.temporal.io/sdk/workflow"
)

// SetOpeningBalance sets, changes, or removes a balance's opening entry in one
// atomic activity, which checks the date against the balance's other
// postings. An omitted date is the time the workflow runs. It writes the same
// state when it runs again, so a retry needs no key.
func SetOpeningBalance(ctx workflow.Context, input jt.SetOpeningBalanceInput) (*jt.SetOpeningBalanceResult, error) {
	ctx = workflow.WithActivityOptions(ctx, workflows.GetDefaultActivityOptions())
	if input.At.IsZero() {
		input.At = workflow.Now(ctx)
	}

	var result jt.SetOpeningBalanceResult
	if err := workflow.ExecuteActivity(ctx, ledgerActivity.SetOpeningBalance, input).Get(ctx, &result); err != nil {
		return nil, fmt.Errorf("set opening balance: %w", err)
	}
	return &result, nil
}
