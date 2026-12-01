package investmenttypes

import (
	"strings"
	"time"

	"cuelang.org/go/cuego"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	errs "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

// TransferInSource is where the units of a transfer in come from, which names
// the equity account its cost is booked against.
type TransferInSource string

const (
	// TransferInOpening is units held before tracking started, booked against
	// "Opening balances".
	TransferInOpening TransferInSource = "opening"
	// TransferInContribution is units moved in later from an account IVFS does
	// not track, booked against "Contributions".
	TransferInContribution TransferInSource = "contribution"
)

// TransferInInput is units of an asset that arrive in an account from outside
// IVFS, such as 10 VWCE bought for 900 EUR before tracking started. With a
// cost they are booked on "Investments" against the source's equity account,
// and the cost is their basis; without one only the units are recorded, and
// their basis is unknown.
type TransferInInput struct {
	IdempotencyKey     string `json:"idempotencyKey" cue:"!~\"^[[:space:]]*$\"" jsonschema:"one key per transfer in meant, so a repeated request records it once"`
	FinancialAccountID int64  `json:"financialAccountId" cue:">0" jsonschema:"the brokerage account the units arrive in"`
	AssetID            int64  `json:"assetId" cue:">0" jsonschema:"the asset transferred in"`
	// Units and Amount are compared as strings, as a decimal is encoded as one.
	// A zero Amount is an omitted one: a cost is booked as a posting, which is
	// more than zero, so a free holding is recorded as one of unknown cost.
	Units  decimal.Decimal `json:"units" cue:"!=\"0\" & !~\"^-\"" jsonschema:"the units transferred in, positive"`
	Amount decimal.Decimal `json:"amount,omitzero" cue:"!~\"^-\"" jsonschema:"what the units cost in total, fees included; omitted when unknown, which leaves their cost basis unknown"`
	// CurrencyCode and Source say how a cost is booked. Without one they are
	// not used, so a form may send the ones it remembers.
	CurrencyCode string           `json:"currencyCode,omitempty" jsonschema:"the currency of the amount, an ISO 4217 code such as EUR; required with an amount"`
	Source       TransferInSource `json:"source,omitempty" cue:"\"\" | \"opening\" | \"contribution\"" jsonschema:"opening for units held before tracking started, contribution for units moved in from an untracked account; required with an amount"`
	OccurredAt   time.Time        `json:"occurredAt" jsonschema:"the instant the units arrived, or tracking started, such as 2026-01-01T00:00:00Z"`
	Description  string           `json:"description,omitempty" jsonschema:"a note"`
	TagIDs       []int64          `json:"tagIds,omitempty" jsonschema:"the tags of the entry, each taken once; only with an amount, as no entry is written without one"`
}

// Validate checks the input against its CUE constraints and its date, then
// what a cost needs, which CUE cannot tie to the amount.
func (i *TransferInInput) Validate() error {
	if err := cuego.Validate(i); err != nil {
		return errs.ValidationError{Err: err}
	}
	if err := validateOccurredAt(i.OccurredAt); err != nil {
		return err
	}
	if !i.HasCost() {
		// Tags belong to an entry, and there is none to keep them.
		if len(i.TagIDs) > 0 {
			return errs.ErrInvalidParameter{Description: "tags need the amount the units cost: without it no journal entry is written to carry them"}
		}
		return nil
	}
	var missing []string
	if strings.TrimSpace(i.CurrencyCode) == "" {
		missing = append(missing, "CurrencyCode")
	}
	if i.Source == "" {
		missing = append(missing, "Source")
	}
	if len(missing) > 0 {
		return errs.ErrMissingRequiredParameter{Parameters: missing}
	}
	return jt.ValidateTagIDs(i.TagIDs)
}

// HasCost reports whether the cost of the units is known, and so booked.
func (i *TransferInInput) HasCost() bool {
	return i.Amount.IsPositive()
}
