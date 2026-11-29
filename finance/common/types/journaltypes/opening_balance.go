package journaltypes

import (
	"errors"
	"fmt"
	"time"

	internalerrors "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/shopspring/decimal"
)

// OpeningBalanceDescription describes every opening balance entry.
const OpeningBalanceDescription = "Opening balance"

// OpeningBalanceKey is the idempotency key of a balance's opening entry. It is
// derived from the balance, so a balance has at most one (ADR 0006).
func OpeningBalanceKey(ledgerAccountID int64) string {
	return fmt.Sprintf("opening-balance:%d", ledgerAccountID)
}

// OpeningBalancePostings books amount on a balance against "Opening balances".
// The amount is in the balance's natural direction, money held for an asset
// and money owed for a liability, so a negative one swaps the sides. Zero
// books nothing, and nil is returned.
func OpeningBalancePostings(balance int64, kind model.LedgerAccountKind, opening int64, amount decimal.Decimal) []PostingInput {
	if amount.IsZero() {
		return nil
	}

	balanceSide, openingSide := naturalSide(kind), model.PostingCredit
	if balanceSide == model.PostingCredit {
		openingSide = model.PostingDebit
	}
	if amount.IsNegative() {
		balanceSide, openingSide = openingSide, balanceSide
	}
	return []PostingInput{
		{LedgerAccountID: balance, Amount: amount.Abs(), Side: balanceSide},
		{LedgerAccountID: opening, Amount: amount.Abs(), Side: openingSide},
	}
}

// OpeningBalanceAmount is what a posting on a balance of kind books, in the
// balance's natural direction: the inverse of OpeningBalancePostings.
func OpeningBalanceAmount(kind model.LedgerAccountKind, amount decimal.Decimal, side model.PostingSide) decimal.Decimal {
	if side == naturalSide(kind) {
		return amount
	}
	return amount.Neg()
}

// naturalSide is the side that grows a balance of kind: a debit for what an
// asset holds, a credit for what a liability owes.
func naturalSide(kind model.LedgerAccountKind) model.PostingSide {
	if kind == model.LedgerAccountLiability {
		return model.PostingCredit
	}
	return model.PostingDebit
}

// SetOpeningBalanceInput sets the opening balance of a balance: a ledger
// account of a financial account, asset or liability, other than a
// brokerage's "Investments".
type SetOpeningBalanceInput struct {
	LedgerAccountID int64 `json:"ledgerAccountId"`
	// OpeningAccountID is the shared "Opening balances" equity account in the
	// balance's currency, which the entry books the other side on.
	OpeningAccountID int64 `json:"openingAccountId"`
	// Amount is in the balance's natural direction. Zero removes the opening
	// entry, unless IfAbsent is set.
	Amount decimal.Decimal `json:"amount"`
	// At must be before every other posting on the balance.
	At time.Time `json:"at"`
	// IfAbsent only books an opening balance the balance does not have yet,
	// as opening a balance does: one with the same amount is returned
	// unchanged, a different amount is a conflict, and zero books nothing.
	IfAbsent bool `json:"ifAbsent,omitempty"`
}

// SetOpeningBalanceResult is the opening entry after the change, none when
// the balance has none.
type SetOpeningBalanceResult struct {
	JournalEntryID *int64 `json:"journalEntryId,omitempty"`
}

// Validate checks the input without the database.
func (i *SetOpeningBalanceInput) Validate() error {
	if i.LedgerAccountID <= 0 || i.OpeningAccountID <= 0 {
		return internalerrors.ValidationError{Err: errors.New("ledger account and opening account must be greater than 0")}
	}
	if i.At.IsZero() {
		return internalerrors.ErrMissingRequiredParameter{Parameters: []string{"At"}}
	}
	return nil
}

// RetrieveOpeningBalanceParams names the balance whose opening balance to
// retrieve.
type RetrieveOpeningBalanceParams struct {
	LedgerAccountID int64 `json:"ledgerAccountId"`
}

// RetrieveOpeningBalanceResult is a balance's opening entry, its amount in the
// balance's natural direction.
type RetrieveOpeningBalanceResult struct {
	JournalEntryID int64           `json:"journalEntryId"`
	Amount         decimal.Decimal `json:"amount"`
	At             time.Time       `json:"at"`
}
