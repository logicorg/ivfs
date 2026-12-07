package coowners

import (
	"fmt"

	cot "github.com/logicorg/ivfs/finance/common/types/coownertypes"
	"github.com/logicorg/ivfs/finance/workflows"
	"go.temporal.io/sdk/workflow"
)

// ListShareBalances is a workflow that lists the share balances an amount on a
// balance is split onto.
func ListShareBalances(ctx workflow.Context, params cot.ListShareBalancesParams) (*cot.ListShareBalancesResult, error) {
	ctx = workflow.WithActivityOptions(ctx, workflows.GetDefaultActivityOptions())

	var result cot.ListShareBalancesResult
	if err := workflow.ExecuteActivity(ctx, ca.ListShareBalances, params).Get(ctx, &result); err != nil {
		return nil, fmt.Errorf("list share balances: %w", err)
	}
	return &result, nil
}
