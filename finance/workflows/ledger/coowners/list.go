package coowners

import (
	"fmt"

	cot "github.com/logicorg/ivfs/finance/common/types/coownertypes"
	"github.com/logicorg/ivfs/finance/workflows"
	"go.temporal.io/sdk/workflow"
)

// ListCoOwners is a workflow that lists the co-owners of a financial account.
func ListCoOwners(ctx workflow.Context, params cot.ListCoOwnersParams) (*cot.ListCoOwnersResult, error) {
	ctx = workflow.WithActivityOptions(ctx, workflows.GetDefaultActivityOptions())

	var result cot.ListCoOwnersResult
	if err := workflow.ExecuteActivity(ctx, ca.ListCoOwners, params).Get(ctx, &result); err != nil {
		return nil, fmt.Errorf("list co-owners: %w", err)
	}
	return &result, nil
}
