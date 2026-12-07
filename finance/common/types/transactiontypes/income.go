package transactiontypes

import (
	"time"

	"cuelang.org/go/cuego"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	errs "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

// RecordIncomeInput is money from an income category arriving in a balance,
// such as a salary paid into a bank account (ADR 0008).
type RecordIncomeInput struct {
	IdempotencyKey         string `json:"idempotencyKey" cue:"!~\"^[[:space:]]*$\"" jsonschema:"one key per income meant, so a repeated request records it once"`
	BalanceLedgerAccountID int64  `json:"balanceLedgerAccountId" cue:">0" jsonschema:"the balance paid into, an asset or liability of a financial account"`
	CategoryID             int64  `json:"categoryId,omitempty" cue:">=0" jsonschema:"the income category it comes from, omitted when a co-owner owns it"`
	// Amount is compared as a string, as a decimal is encoded as one.
	Amount           decimal.Decimal `json:"amount" cue:"!=\"0\" & !~\"^-\"" jsonschema:"the amount received, positive"`
	OccurredAt       time.Time       `json:"occurredAt" jsonschema:"the instant it arrived, such as 2026-10-03T10:00:00Z"`
	Description      string          `json:"description,omitempty" jsonschema:"a note, such as the payer's name"`
	TagIDs           []int64         `json:"tagIds,omitempty" jsonschema:"the tags of the entry, each taken once"`
	Counterparty     string          `json:"counterparty,omitempty" jsonschema:"who paid, such as the employer, by name; created when no counterparty has it yet"`
	OwnedByMe        bool            `json:"ownedByMe,omitempty" jsonschema:"paid into a joint account, the whole amount is the person's income, not split between the co-owners"`
	OwnedByCoOwnerID int64           `json:"ownedByCoOwnerId,omitempty" cue:">=0" jsonschema:"paid into a joint account, the counterparty id of the co-owner the whole amount belongs to, such as their deposit; categoryId is omitted with it"`
}

// Validate checks the input against its CUE constraints, its date, its owner
// and category, its tag ids, and its counterparty.
func (i *RecordIncomeInput) Validate() error {
	if err := cuego.Validate(i); err != nil {
		return errs.ValidationError{Err: err}
	}
	if err := validateOccurredAt(i.OccurredAt); err != nil {
		return err
	}
	if err := validateIncomeOwner(i.OwnedByMe, i.OwnedByCoOwnerID, i.CategoryID); err != nil {
		return err
	}
	if err := validateCounterparty(i.Counterparty); err != nil {
		return err
	}
	return jt.ValidateTagIDs(i.TagIDs)
}
