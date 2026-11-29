package journal

import (
	"fmt"

	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	"github.com/logicorg/ivfs/finance/workflows"
	"go.temporal.io/sdk/workflow"
)

// RetrieveOpeningBalance returns a balance's opening entry, failing with
// ErrNotFound when it has none.
func RetrieveOpeningBalance(ctx workflow.Context, params jt.RetrieveOpeningBalanceParams) (*jt.RetrieveOpeningBalanceResult, error) {
	ctx = workflow.WithActivityOptions(ctx, workflows.GetDefaultActivityOptions())

	var result jt.RetrieveOpeningBalanceResult
	if err := workflow.ExecuteActivity(ctx, ledgerActivity.RetrieveOpeningBalance, params).Get(ctx, &result); err != nil {
		return nil, fmt.Errorf("retrieve opening balance: %w", err)
	}
	return &result, nil
}
