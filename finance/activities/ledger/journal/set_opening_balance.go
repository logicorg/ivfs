package journal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/logicorg/ivfs/finance/activities/ledger/internal/deletion"
	"github.com/logicorg/ivfs/finance/activities/ledger/internal/joint"
	"github.com/logicorg/ivfs/finance/activities/ledger/internal/posting"
	cot "github.com/logicorg/ivfs/finance/common/types/coownertypes"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	lt "github.com/logicorg/ivfs/finance/common/types/ledgertypes"
	internalerrors "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/shopspring/decimal"
	"github.com/uptrace/bun"
)

// SetOpeningBalance sets or changes the opening balance of a balance in one
// transaction: it posts the opening entry when there is none, replaces it in
// place when there is one (same id and key), and deletes it for zero, which
// frees the key. With IfAbsent it only posts a missing one, as opening a
// balance does. The other side books on the shared "Opening balances"
// account of the balance's currency, less each co-owner's part on a joint
// account, which books on their share balance instead.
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
		openingID, err := openingBalancesAccountIDTx(ctx, tx, input.LedgerAccountID)
		if err != nil {
			return err
		}
		existing, err := posting.FindEntryByIdempotencyKeyTx(ctx, tx, key)
		if err != nil {
			return err
		}
		shares, err := joint.ShareBalancesTx(ctx, tx, input.LedgerAccountID)
		if err != nil {
			return err
		}
		lockedLedgerIDs := []int64{input.LedgerAccountID}
		if openingID != 0 {
			lockedLedgerIDs = append(lockedLedgerIDs, openingID)
		}
		for _, share := range shares {
			if share.LedgerAccountID != 0 {
				lockedLedgerIDs = append(lockedLedgerIDs, share.LedgerAccountID)
			}
		}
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

		balance, err := openingBalanceAccountTx(ctx, tx, input.LedgerAccountID)
		if err != nil {
			return err
		}
		if openingID == 0 {
			return internalerrors.ErrInvalidParameter{
				Description: fmt.Sprintf("%q has no shared %q account in its currency to book against; add a balance in that currency to create it",
					balance.Name, lt.OpeningBalancesAccountName),
			}
		}

		entry, postings, err := lockOpeningEntryTx(ctx, tx, key, lockedLedgerIDs)
		if err != nil {
			return err
		}

		if input.IfAbsent && entry != nil {
			// Zero is no opening balance given, so it leaves the one there.
			if !input.Amount.IsZero() {
				current := jt.OpeningEntryAmount(balance, postings)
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

		split, err := splitOpeningTx(ctx, tx, balance, jt.OpeningBalancePostings(balance.ID, balance.Kind, openingID, input.Amount), shares)
		if err != nil {
			return err
		}
		post := jt.PostJournalEntryInput{
			IdempotencyKey: key,
			OccurredAt:     input.At,
			Description:    ptr.NewPtr(jt.OpeningBalanceDescription),
			Postings:       split,
		}
		if entry == nil {
			id, err := posting.PostJournalEntryTx(ctx, tx, post)
			if err != nil {
				return err
			}
			result.JournalEntryID = &id
			return nil
		}

		// A replace keeps what the person added to the entry since, its
		// description, tags and metadata, and changes only what an opening
		// balance is.
		post.Description, post.Metadata = entry.Description, entry.Metadata
		if err := tx.NewSelect().Model((*model.JournalEntryTag)(nil)).Column("tag_id").
			Where("journal_entry_id = ?", entry.ID).Scan(ctx, &post.TagIDs); err != nil {
			return fmt.Errorf("load journal entry tags: %w", err)
		}
		touchedLedgerIDs := make([]int64, 0, len(postings))
		for _, p := range postings {
			touchedLedgerIDs = append(touchedLedgerIDs, p.LedgerAccountID)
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

// splitOpeningTx moves each co-owner's part of a joint account's opening
// balance from "Opening balances", the second of postings, to their share
// balance on the same side: the money held, or owed, was partly theirs before
// tracking started. A part that rounds to zero posts nothing, and so does
// "Opening balances" when the parts leave it nothing.
func splitOpeningTx(ctx context.Context, tx bun.Tx, balance *model.LedgerAccount, postings []jt.PostingInput, shares []joint.ShareBalance) ([]jt.PostingInput, error) {
	if len(shares) == 0 {
		return postings, nil
	}
	if err := joint.RequireAll(shares, balance.ID); err != nil {
		return nil, err
	}
	var precision int32
	if err := tx.NewSelect().Model((*model.Currency)(nil)).Column("precision").Where("id = ?", balance.CurrencyID).Scan(ctx, &precision); err != nil {
		return nil, fmt.Errorf("load the precision of currency %d: %w", balance.CurrencyID, err)
	}

	ratios := make([]decimal.Decimal, len(shares))
	for i, share := range shares {
		ratios[i] = share.Share
	}
	opening := postings[1]
	split := []jt.PostingInput{postings[0]}
	for i, part := range cot.Split(opening.Amount, precision, ratios) {
		if part.IsZero() {
			continue
		}
		split = append(split, jt.PostingInput{LedgerAccountID: shares[i].LedgerAccountID, Amount: part, Side: opening.Side})
		opening.Amount = opening.Amount.Sub(part)
	}
	if !opening.Amount.IsZero() {
		split = append(split, opening)
	}
	return split, nil
}

// openingBalancesAccountIDTx finds the shared "Opening balances" account in
// the currency of the balance, before anything is locked, so it can be locked
// with the balance. Zero is none, or no such balance.
func openingBalancesAccountIDTx(ctx context.Context, tx bun.Tx, balanceID int64) (int64, error) {
	var id int64
	err := tx.NewSelect().Model((*model.LedgerAccount)(nil)).Column("la.id").
		Where("la.kind = ?", model.LedgerAccountEquity).
		Where("la.financial_account_id IS NULL").
		Where("lower(la.name) = lower(?)", lt.OpeningBalancesAccountName).
		Where("la.currency_id = (SELECT currency_id FROM ledger.ledger_account WHERE id = ?)", balanceID).
		Scan(ctx, &id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("find the opening balances account: %w", err)
	}
	return id, nil
}

// openingBalanceAccountTx loads the balance, refusing an account that cannot
// have an opening balance: one that is not a balance, or a brokerage's
// "Investments", whose holdings open through trades.
func openingBalanceAccountTx(ctx context.Context, tx bun.Tx, balanceID int64) (*model.LedgerAccount, error) {
	var balance model.LedgerAccount
	if err := tx.NewSelect().Model(&balance).Where("la.id = ?", balanceID).Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, internalerrors.ErrNotFound{ResourceType: "LedgerAccount", ID: balanceID}
		}
		return nil, fmt.Errorf("load ledger account %d: %w", balanceID, err)
	}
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
	return &balance, nil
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
	var (
		earliestID int64
		earliestAt time.Time
	)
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
	err := query.Scan(ctx, &earliestID, &earliestAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find the earliest posting on %q: %w", balance.Name, err)
	}
	if input.At.Before(earliestAt) {
		return nil
	}
	return internalerrors.ErrInvalidParameter{
		Description: fmt.Sprintf("the opening balance of %q must be dated before %s, when journal entry %d, its earliest posting, occurred",
			balance.Name, earliestAt.UTC().Format("2006-01-02 15:04:05 MST"), earliestID),
	}
}
