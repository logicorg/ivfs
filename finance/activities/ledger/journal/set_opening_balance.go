package journal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/logicorg/ivfs/finance/activities/ledger/internal/deletion"
	"github.com/logicorg/ivfs/finance/activities/ledger/internal/posting"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	internalerrors "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/shopspring/decimal"
	"github.com/uptrace/bun"
)

// SetOpeningBalance sets or changes the opening balance of a balance in one
// transaction (ADR 0006): it posts the opening entry when there is none,
// replaces it in place when there is one (same id and key, ADR 0017), and
// deletes it for zero, which frees the key (ADR 0011). With IfAbsent it only
// posts a missing one, as opening a balance does.
//
// The date must come before every other posting on the balance, or the
// running balance before it would be wrong. The balance is locked first, so a
// posting cannot slip in between that check and the write. Running it again
// writes the same state, so a retry needs no key of its own.
func (a *Activities) SetOpeningBalance(ctx context.Context, input jt.SetOpeningBalanceInput) (*jt.SetOpeningBalanceResult, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}
	db, err := a.Pools.For(ctx)
	if err != nil {
		return nil, err
	}

	result := &jt.SetOpeningBalanceResult{}
	key := jt.OpeningBalanceKey(input.LedgerAccountID)
	err = db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		existing, err := posting.FindEntryByIdempotencyKeyTx(ctx, tx, key)
		if err != nil {
			return err
		}
		lockedLedgerIDs := []int64{input.LedgerAccountID, input.OpeningAccountID}
		if existing != nil {
			_, entryLedgerIDs, err := deletion.AccountsOfTx(ctx, tx, []int64{existing.ID})
			if err != nil {
				return err
			}
			lockedLedgerIDs = append(lockedLedgerIDs, entryLedgerIDs...)
		}
		if err := deletion.LockAccountsTx(ctx, tx, nil, lockedLedgerIDs); err != nil {
			return err
		}

		balance, err := openingBalanceAccountsTx(ctx, tx, input.LedgerAccountID, input.OpeningAccountID)
		if err != nil {
			return err
		}

		entry, postings, err := lockOpeningEntryTx(ctx, tx, key, lockedLedgerIDs)
		if err != nil {
			return err
		}

		if input.IfAbsent && entry != nil {
			// Zero is no opening balance given, so it leaves the one there.
			if !input.Amount.IsZero() {
				current := openingAmount(balance, postings)
				if !current.Equal(input.Amount) {
					return internalerrors.ErrResourceConflict{
						ResourceType: "LedgerAccount",
						Reason: fmt.Sprintf("balance %q already has an opening balance of %s; change it from the ledger account page",
							balance.Name, current),
					}
				}
			}
			result.JournalEntryID = &entry.ID
			return nil
		}
		if input.IfAbsent && input.Amount.IsZero() {
			return nil
		}

		if err := checkOpenTx(ctx, tx, balance); err != nil {
			return err
		}

		if input.Amount.IsZero() {
			if entry == nil {
				return nil
			}
			return deletion.DeleteEntryTx(ctx, tx, entry.ID)
		}

		if err := checkBeforeOtherPostingsTx(ctx, tx, balance, entry, input); err != nil {
			return err
		}

		post := jt.PostJournalEntryInput{
			IdempotencyKey: key,
			OccurredAt:     input.At,
			Description:    ptr.NewPtr(jt.OpeningBalanceDescription),
			Postings:       jt.OpeningBalancePostings(balance.ID, balance.Kind, input.OpeningAccountID, input.Amount),
		}
		if entry == nil {
			id, err := posting.PostJournalEntryTx(ctx, tx, post)
			if err != nil {
				return err
			}
			result.JournalEntryID = &id
			return nil
		}

		// A replace keeps what the person added to the entry since, its tags
		// and metadata, and changes only what an opening balance is.
		post.Metadata = entry.Metadata
		if err := tx.NewSelect().Model((*model.JournalEntryTag)(nil)).Column("tag_id").
			Where("journal_entry_id = ?", entry.ID).Scan(ctx, &post.TagIDs); err != nil {
			return fmt.Errorf("load journal entry tags: %w", err)
		}
		_, touchedLedgerIDs, err := deletion.AccountsOfTx(ctx, tx, []int64{entry.ID})
		if err != nil {
			return err
		}
		if err := posting.RewriteEntryTx(ctx, tx, entry, post, nil, touchedLedgerIDs); err != nil {
			return err
		}
		result.JournalEntryID = &entry.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// openingBalanceAccountsTx loads the balance and the account the opening
// entry books against, refusing an account that cannot have an opening
// balance: one that is not a balance, a brokerage's "Investments", whose
// holdings open through trades (ADR 0009), or an opening account that is not
// the shared equity account of the balance's currency.
func openingBalanceAccountsTx(ctx context.Context, tx bun.Tx, balanceID, openingID int64) (*model.LedgerAccount, error) {
	var accounts []*model.LedgerAccount
	if err := tx.NewSelect().Model(&accounts).Where("la.id IN (?)", bun.List([]int64{balanceID, openingID})).Scan(ctx); err != nil {
		return nil, fmt.Errorf("load ledger accounts: %w", err)
	}
	balanceIdx := slices.IndexFunc(accounts, func(a *model.LedgerAccount) bool { return a.ID == balanceID })
	if balanceIdx < 0 {
		return nil, internalerrors.ErrNotFound{ResourceType: "LedgerAccount", ID: balanceID}
	}
	balance := accounts[balanceIdx]
	isBalanceKind := balance.Kind == model.LedgerAccountAsset || balance.Kind == model.LedgerAccountLiability
	if !isBalanceKind || balance.FinancialAccountID == nil {
		return nil, internalerrors.ErrInvalidParameter{
			Description: fmt.Sprintf("%q cannot have an opening balance: only an asset or liability of a financial account can", balance.Name),
		}
	}
	if balance.IsBrokerageInvestments() {
		return nil, internalerrors.ErrInvalidParameter{
			Description: fmt.Sprintf("%q cannot have an opening balance: holdings open through trades", balance.Name),
		}
	}

	openingIdx := slices.IndexFunc(accounts, func(a *model.LedgerAccount) bool { return a.ID == openingID })
	if openingIdx < 0 {
		return nil, internalerrors.ErrNotFound{ResourceType: "LedgerAccount", ID: openingID}
	}
	opening := accounts[openingIdx]
	if opening.Kind != model.LedgerAccountEquity || opening.FinancialAccountID != nil || opening.CurrencyID != balance.CurrencyID {
		return nil, internalerrors.ErrInvalidParameter{
			Description: fmt.Sprintf("%q is not the shared equity account of the currency of %q", opening.Name, balance.Name),
		}
	}
	return balance, nil
}

// lockOpeningEntryTx locks the opening entry, if there is one, and returns it
// with its postings. Another writer may have replaced it between the first
// read and the account locks, onto accounts this transaction does not hold;
// failing lets the activity run again from what is there now.
func lockOpeningEntryTx(ctx context.Context, tx bun.Tx, key string, lockedLedgerIDs []int64) (*model.JournalEntry, []model.Posting, error) {
	var entry model.JournalEntry
	err := tx.NewSelect().Model(&entry).Where("je.idempotency_key = ?", key).For("UPDATE").Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("lock opening entry: %w", err)
	}

	var postings []model.Posting
	if err := tx.NewSelect().Model(&postings).Where("journal_entry_id = ?", entry.ID).Scan(ctx); err != nil {
		return nil, nil, fmt.Errorf("load opening entry postings: %w", err)
	}
	for _, p := range postings {
		if !slices.Contains(lockedLedgerIDs, p.LedgerAccountID) {
			return nil, nil, fmt.Errorf("opening entry %d changed while its accounts were being locked", entry.ID)
		}
	}
	return &entry, postings, nil
}

// openingAmount is what the entry's postings book on the balance, in its
// natural direction.
func openingAmount(balance *model.LedgerAccount, postings []model.Posting) (amount decimal.Decimal) {
	for _, p := range postings {
		if p.LedgerAccountID == balance.ID {
			amount = amount.Add(jt.OpeningBalanceAmount(balance.Kind, p.Amount, p.Side))
		}
	}
	return amount
}

// checkOpenTx refuses a balance that is closed, or whose financial account or
// institution is: the opening balance of something closed is history.
func checkOpenTx(ctx context.Context, tx bun.Tx, balance *model.LedgerAccount) error {
	if balance.ClosedAt != nil {
		return internalerrors.ErrResourceClosed{ResourceType: "LedgerAccount", ID: balance.ID}
	}
	var account model.FinancialAccount
	if err := tx.NewSelect().Model(&account).Relation("Institution").Where("fa.id = ?", *balance.FinancialAccountID).Scan(ctx); err != nil {
		return fmt.Errorf("load financial account %d: %w", *balance.FinancialAccountID, err)
	}
	if account.ClosedAt != nil {
		return internalerrors.ErrResourceClosed{ResourceType: "FinancialAccount", ID: account.ID}
	}
	if account.Institution != nil && account.Institution.ClosedAt != nil {
		return internalerrors.ErrResourceClosed{ResourceType: "Institution", ID: account.Institution.ID}
	}
	return nil
}

// checkBeforeOtherPostingsTx refuses a date on or after the earliest posting
// on the balance other than the opening entry's own, which a change of amount
// alone always passes.
func checkBeforeOtherPostingsTx(ctx context.Context, tx bun.Tx, balance *model.LedgerAccount, entry *model.JournalEntry, input jt.SetOpeningBalanceInput) error {
	var earliest struct {
		ID         int64
		OccurredAt sql.NullTime
	}
	query := tx.NewSelect().
		TableExpr("ledger.posting AS p").
		Join("JOIN ledger.journal_entry AS je ON je.id = p.journal_entry_id").
		ColumnExpr("je.id, je.occurred_at").
		Where("p.ledger_account_id = ?", balance.ID).
		OrderExpr("je.occurred_at, je.id").
		Limit(1)
	if entry != nil {
		query = query.Where("je.id <> ?", entry.ID)
	}
	err := query.Scan(ctx, &earliest.ID, &earliest.OccurredAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find the earliest posting on %q: %w", balance.Name, err)
	}
	if input.At.Before(earliest.OccurredAt.Time) {
		return nil
	}
	return internalerrors.ErrInvalidParameter{
		Description: fmt.Sprintf("the opening balance of %q must be dated before %s, when journal entry %d, its earliest posting, occurred",
			balance.Name, earliest.OccurredAt.Time.UTC().Format("2006-01-02 15:04:05 MST"), earliest.ID),
	}
}
