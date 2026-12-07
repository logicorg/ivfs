package counterparties

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	cpt "github.com/logicorg/ivfs/finance/common/types/counterpartytypes"
	internalerrors "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/uptrace/bun"
)

// ClearCounterpartyReferences removes the counterparty from every journal entry
// that refers to it, so that it can be deleted (ADR 0016). Postings and
// movements are untouched, so no balance or holding changes. A retry finds
// nothing left to clear and reports 0.
//
// A co-owner of an account is refused with ErrResourceConflict and nothing is
// cleared: they stay for the account's life, so the delete that follows would
// fail anyway, after the entries had lost their name.
func (a *Activities) ClearCounterpartyReferences(ctx context.Context, input cpt.ClearCounterpartyReferencesInput) (*cpt.ClearCounterpartyReferencesResult, error) {
	db, err := a.Pools.For(ctx)
	if err != nil {
		return nil, err
	}

	if err := input.Validate(); err != nil {
		return nil, err
	}

	result := &cpt.ClearCounterpartyReferencesResult{}
	err = db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := refuseCoOwnerTx(ctx, tx, input.CounterpartyID); err != nil {
			return err
		}
		res, err := tx.NewUpdate().Model((*model.JournalEntry)(nil)).
			Set("counterparty_id = NULL").
			Set("updated_at = now()").
			Where("counterparty_id = ?", input.CounterpartyID).
			Exec(ctx)
		if err != nil {
			return fmt.Errorf("clear counterparty references: %w", err)
		}
		if result.Cleared, err = res.RowsAffected(); err != nil {
			return fmt.Errorf("count cleared counterparty references: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// refuseCoOwnerTx returns ErrResourceConflict naming the accounts the
// counterparty co-owns, or nil when it co-owns none. A co-owner recorded after
// the check is still caught by the delete's foreign key, with a terser reason.
func refuseCoOwnerTx(ctx context.Context, tx bun.Tx, counterpartyID int64) error {
	var names []string
	err := tx.NewSelect().Model((*model.FinancialAccount)(nil)).Column("fa.name").
		Join("JOIN account.financial_account_co_owner AS fco ON fco.financial_account_id = fa.id").
		Where("fco.counterparty_id = ?", counterpartyID).
		OrderExpr("fa.id").
		Scan(ctx, &names)
	if err != nil {
		return fmt.Errorf("list accounts the counterparty co-owns: %w", err)
	}
	if len(names) == 0 {
		return nil
	}
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = strconv.Quote(name)
	}
	return internalerrors.ErrResourceConflict{
		ResourceType: "Counterparty",
		Reason: fmt.Sprintf("it co-owns %s, and a co-owner stays for the account's life: settle and delete the account first",
			strings.Join(quoted, ", ")),
	}
}
