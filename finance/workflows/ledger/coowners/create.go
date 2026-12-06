package coowners

import (
	"fmt"

	cot "github.com/logicorg/ivfs/finance/common/types/coownertypes"
	"github.com/logicorg/ivfs/finance/workflows"
	"go.temporal.io/sdk/workflow"
)

// CreateCoOwners is a workflow that makes a financial account joint.
func CreateCoOwners(ctx workflow.Context, input cot.CreateCoOwnersInput) (*cot.CreateCoOwnersResult, error) {
	ctx = workflow.WithActivityOptions(ctx, workflows.GetDefaultActivityOptions())

	var result cot.CreateCoOwnersResult
	if err := workflow.ExecuteActivity(ctx, ca.CreateCoOwners, input).Get(ctx, &result); err != nil {
		return nil, fmt.Errorf("create co-owners: %w", err)
	}
	return &result, nil
}
