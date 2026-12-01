package portfoliotypes

import (
	"time"

	"cuelang.org/go/cuego"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	lt "github.com/logicorg/ivfs/finance/common/types/ledgertypes"
	"github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/shopspring/decimal"
)

// RegisterInvestmentTradeInput records one buy or sell and its cash-side
// journal entry in one atomic operation, or a transfer in and the entry that
// books its cost against an equity account.
type RegisterInvestmentTradeInput struct {
	// Kind is the movement's kind: a trade or a transfer in. None is a trade, as
	// the inputs written before the field existed are.
	Kind               model.PositionMovementKind `json:"kind,omitempty"`
	Entry              jt.PostJournalEntryInput   `json:"entry" cue:"{idempotencyKey: !=\"\"}"`
	FinancialAccountID int64                      `json:"financialAccountID" cue:">0"`
	AssetID            int64                      `json:"assetID" cue:">0"`
	UnitsDelta         decimal.Decimal            `json:"unitsDelta" cue:"!=\"0\""`
	// CostBasisAmount is what the units cost, or minus what was removed from the
	// cost basis by a sale, in CostBasisCurrencyID. The two are given together or
	// not at all. A sale without one removes the average cost, worked out when
	// read (ADR 0009), and a buy without one leaves the basis unknown.
	CostBasisAmount     *decimal.Decimal `json:"costBasisAmount,omitempty"`
	CostBasisCurrencyID *int64           `json:"costBasisCurrencyID,omitempty" cue:">0"`
}

// Validate checks the trade. The units are compared as a string because a
// decimal is encoded as one, so a numeric bound would never match it. The rules
// that CUE cannot express are checked here: the entry has to be valid on its own,
// and the cost basis amount and currency are given together or not at all.
func (i *RegisterInvestmentTradeInput) Validate() error {
	if err := cuego.Validate(i); err != nil {
		return errors.ValidationError{Err: err}
	}

	if err := i.Entry.Validate(); err != nil {
		return err
	}

	if (i.CostBasisAmount == nil) != (i.CostBasisCurrencyID == nil) {
		return errors.ErrInvalidParameter{Description: "cost basis amount and currency must be given together"}
	}

	switch i.MovementKind() {
	case model.PositionMovementTrade:
	case model.PositionMovementTransferIn:
		if !i.UnitsDelta.IsPositive() {
			return errors.ErrInvalidParameter{Description: "a transfer in must add units"}
		}
		// The entry books what the units cost, so the basis is that cost.
		// A cost of zero would be a posting of zero, which no entry may have.
		if i.CostBasisAmount == nil || !i.CostBasisAmount.IsPositive() {
			return errors.ErrInvalidParameter{Description: "a transfer in registered with an entry needs the cost the entry books as its basis, more than zero; register one of an unknown cost with RegisterPositionMovement"}
		}
	default:
		return errors.ErrInvalidParameter{Description: "a movement registered with its entry is a trade or a transfer in, not " + string(i.Kind)}
	}

	return nil
}

// MovementKind returns the kind of the movement, which is a trade when none is
// given.
func (i *RegisterInvestmentTradeInput) MovementKind() model.PositionMovementKind {
	if i.Kind == "" {
		return model.PositionMovementTrade
	}
	return i.Kind
}

type RegisterInvestmentTradeResult struct {
	JournalEntryID     int64 `json:"journalEntryId"`
	PositionMovementID int64 `json:"positionMovementId"`
	// Warnings lists the holdings that are negative after the trade, which was
	// written regardless.
	Warnings []lt.NegativeHolding `json:"warnings,omitempty"`
}

type PositionAtParams struct {
	FinancialAccountID int64     `json:"financialAccountId" cue:">0"`
	AssetID            int64     `json:"assetId" cue:">0"`
	At                 time.Time `json:"at"`
}

func (i *PositionAtParams) Validate() error {
	err := cuego.Validate(i)
	if err != nil {
		return errors.ValidationError{Err: err}
	}
	return nil
}

type PositionAtResult struct {
	FinancialAccountID int64
	AssetID            int64
	Units              decimal.Decimal
}
