package accounts

import (
	"context"
	"fmt"
	act "github.com/logicorg/ivfs/finance/common/types/accounttypes"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/uptrace/bun"
)

// ListFinancialAccounts searches financial accounts by institution and/or a
// case-insensitive substring of the account's or the institution's name, the
// way a caller resolving something like "revolut eur" from natural language
// would. Each result carries its Institution, its LedgerAccounts (with their
// Currency) and its CoOwners (with their Counterparty), so the caller can
// disambiguate between candidates, and tell a joint account, without a further
// round trip.
func (a *Activities) ListFinancialAccounts(ctx context.Context, params act.ListFinancialAccountsParams) (*act.ListFinancialAccountsResult, error) {
	db, err := a.Pools.For(ctx)
	if err != nil {
		return nil, err
	}

	if err := params.Validate(); err != nil {
		return nil, err
	}

	accounts := make([]model.FinancialAccount, 0)
	query := db.NewSelect().Model(&accounts).
		Relation("Institution").
		Relation("LedgerAccounts").
		Relation("LedgerAccounts.Currency").
		// Ordered as ListCoOwners orders them, so every form lists them alike.
		Relation("CoOwners", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.OrderExpr("lower(counterparty.name), fco.counterparty_id")
		}).
		Relation("CoOwners.Counterparty").
		OrderExpr("fa.name ASC").
		Limit(act.MaxFinancialAccountsResult)
	if params.InstitutionID != nil {
		query = query.Where("fa.institution_id = ?", *params.InstitutionID)
	}
	if params.NameContains != "" {
		query = query.Where("fa.name ILIKE ?", "%"+params.NameContains+"%")
	}
	if params.InstitutionNameContains != "" {
		query = query.Where(
			"EXISTS (SELECT 1 FROM institution.institution AS i WHERE i.id = fa.institution_id AND i.name ILIKE ?)",
			"%"+params.InstitutionNameContains+"%",
		)
	}
	if !params.IncludeClosed {
		query = query.Where("fa.closed_at IS NULL")
	}

	if err := query.Scan(ctx); err != nil {
		return nil, fmt.Errorf("list financial accounts: %w", err)
	}
	return &act.ListFinancialAccountsResult{FinancialAccounts: accounts}, nil
}
