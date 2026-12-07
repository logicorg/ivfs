package transactiontypes

import (
	"time"

	"cuelang.org/go/cuego"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	errs "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

// RecordExpenseInput is money paid from a balance for an expense category,
// such as groceries paid by card (ADR 0008).
type RecordExpenseInput struct {
	IdempotencyKey         string `json:"idempotencyKey" cue:"!~\"^[[:space:]]*$\"" jsonschema:"one key per expense meant, so a repeated request records it once"`
	BalanceLedgerAccountID int64  `json:"balanceLedgerAccountId" cue:">0" jsonschema:"the balance paid from, an asset or liability of a financial account"`
	CategoryID             int64  `json:"categoryId,omitempty" cue:">=0" jsonschema:"the expense category paid for, omitted when the expense has lines"`
	// Amount is compared as a string, as a decimal is encoded as one.
	Amount           decimal.Decimal `json:"amount" cue:"!=\"0\" & !~\"^-\"" jsonschema:"the amount paid, positive"`
	OccurredAt       time.Time       `json:"occurredAt" jsonschema:"the instant it was paid, such as 2026-10-03T10:00:00Z"`
	Description      string          `json:"description,omitempty" jsonschema:"a note, such as the shop's name"`
	TagIDs           []int64         `json:"tagIds,omitempty" jsonschema:"the tags of the entry, each taken once"`
	Lines            []Split         `json:"lines,omitempty" jsonschema:"what the payment was spent on, for one spent on several things, adding up to the amount; categoryId is omitted with them"`
	Counterparty     string          `json:"counterparty,omitempty" jsonschema:"who was paid, such as the shop, by name; created when no counterparty has it yet"`
	OwnedByMe        bool            `json:"ownedByMe,omitempty" jsonschema:"paid from a joint account, the whole amount is the person's expense, not split between the co-owners"`
	OwnedByCoOwnerID int64           `json:"ownedByCoOwnerId,omitempty" cue:">=0" jsonschema:"paid from a joint account, the counterparty id of the co-owner the whole amount is owed by; categoryId and lines are omitted with it"`
}

// Validate checks the input against its CUE constraints, its date, its owner,
// its category or lines, its tag ids, and its counterparty.
func (i *RecordExpenseInput) Validate() error {
	if err := cuego.Validate(i); err != nil {
		return errs.ValidationError{Err: err}
	}
	if err := validateOccurredAt(i.OccurredAt); err != nil {
		return err
	}
	if err := validateExpenseOwner(i.OwnedByMe, i.OwnedByCoOwnerID, i.CategoryID, i.Amount, i.Lines); err != nil {
		return err
	}
	if err := validateCounterparty(i.Counterparty); err != nil {
		return err
	}
	return jt.ValidateTagIDs(i.TagIDs)
}
