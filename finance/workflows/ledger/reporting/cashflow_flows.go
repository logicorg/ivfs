package reporting

import (
	"fmt"

	ledgeractivity "github.com/logicorg/ivfs/finance/activities/ledger/reporting"
	rpt "github.com/logicorg/ivfs/finance/common/types/reportingtypes"
	"github.com/logicorg/ivfs/finance/workflows"
	"go.temporal.io/sdk/workflow"
)

// CashflowFlows reports, by currency over a period, what moved into and out
// of investments, other currencies, and debts.
func CashflowFlows(ctx workflow.Context, params rpt.CashflowFlowsParams) (*rpt.CashflowFlowsResult, error) {
	ctx = workflow.WithActivityOptions(ctx, workflows.GetDefaultActivityOptions())
	la := (*ledgeractivity.Activities)(nil)

	var result rpt.CashflowFlowsResult
	if err := workflow.ExecuteActivity(ctx, la.CashflowFlows, params).Get(ctx, &result); err != nil {
		return nil, fmt.Errorf("report cashflow flows: %w", err)
	}
	return &result, nil
}
