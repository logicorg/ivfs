package accountsetuptypes

import (
	"errors"
	"time"

	errs "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

// SetOpeningBalanceInput sets or changes the opening balance of a balance
// after it was opened (ADR 0006).
type SetOpeningBalanceInput struct {
	LedgerAccountID int64 `json:"ledgerAccountId"`
	// Amount is the money held, or owed for a liability; zero removes the
	// opening balance.
	Amount decimal.Decimal `json:"amount"`
	// At is when the opening balance holds, before every other posting on the
	// balance; the time of the request if omitted.
	At time.Time `json:"at,omitzero"`
}

// Validate checks the input without the database.
func (i *SetOpeningBalanceInput) Validate() error {
	if i.LedgerAccountID <= 0 {
		return errs.ValidationError{Err: errors.New("ledger account id must be greater than 0")}
	}
	return nil
}

// SetOpeningBalanceResult is the balance's opening entry after the change,
// none when it has none.
type SetOpeningBalanceResult struct {
	JournalEntryID *int64 `json:"journalEntryId,omitempty"`
}
