// Package coowners holds the ledger activities that manage the co-owners of
// joint accounts.
package coowners

import (
	"context"
	"fmt"

	"github.com/logicorg/ivfs/internal/pkg/tenancy"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/uptrace/bun"
)

// Activities groups the co-owner activities so Temporal registers them together.
type Activities struct{ Pools tenancy.Pools }

// listCoOwners returns the co-owners of an account, ordered by counterparty
// name, and an empty slice rather than nil when it has none.
func listCoOwners(ctx context.Context, db bun.IDB, financialAccountID int64) ([]model.FinancialAccountCoOwner, error) {
	coOwners := []model.FinancialAccountCoOwner{}
	err := db.NewSelect().Model(&coOwners).
		Relation("Counterparty").
		Where("fco.financial_account_id = ?", financialAccountID).
		OrderExpr("lower(counterparty.name), fco.counterparty_id").
		Scan(ctx)
	if err != nil {
		return nil, fmt.Errorf("list co-owners: %w", err)
	}
	return coOwners, nil
}
