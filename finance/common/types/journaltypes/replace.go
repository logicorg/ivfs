package journaltypes

import (
	"errors"
	"fmt"
	"time"

	lt "github.com/logicorg/ivfs/finance/common/types/ledgertypes"
	internalerrors "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/shopspring/decimal"
)

// ReplaceJournalEntryInput states what a posted entry is after a correction:
// its date, description, metadata, postings, position movements, and, when
// UpdateCounterparty is set, its counterparty. The entry keeps its id, its
// keys, and its times.
type ReplaceJournalEntryInput struct {
	JournalEntryID int64             `json:"journalEntryId"`
	OccurredAt     time.Time         `json:"occurredAt"`
	Description    *string           `json:"description,omitempty"`
	Metadata       map[string]string `json:"metadata,omitempty"`
	Postings       []PostingInput    `json:"postings"`
	// Movements are the units the entry moves, and none for an entry that is
	// not a trade, a vest, or a transfer in.
	Movements []ReplaceMovementInput `json:"movements,omitempty"`
	// TagIDs replace the tags of the entry, and none clears them.
	TagIDs []int64 `json:"tagIds,omitempty"`
	// CounterpartyID replaces the entry's counterparty when
	// UpdateCounterparty is set, and none clears it. Unset, the entry keeps
	// the one it has: a transfer or a trade carries none, and replacing from
	// it would clear it.
	CounterpartyID     *int64 `json:"counterpartyId,omitempty"`
	UpdateCounterparty bool   `json:"updateCounterparty,omitempty"`
}

// ReplaceMovementInput is one position movement of a replaced entry. It takes
// the entry's date and external id.
type ReplaceMovementInput struct {
	Kind               model.PositionMovementKind `json:"kind"`
	FinancialAccountID int64                      `json:"financialAccountId"`
	AssetID            int64                      `json:"assetId"`
	UnitsDelta         decimal.Decimal            `json:"unitsDelta"`
	// CostBasisAmount and CostBasisCurrencyID are given together or not at all,
	// as for a trade.
	CostBasisAmount     *decimal.Decimal `json:"costBasisAmount,omitempty"`
	CostBasisCurrencyID *int64           `json:"costBasisCurrencyId,omitempty"`
}

// ReplaceJournalEntryResult carries the ids of the movements written, in the
// order of the input, and the holdings that are negative after the replace,
// which was made regardless.
type ReplaceJournalEntryResult struct {
	JournalEntryID      int64                `json:"journalEntryId"`
	PositionMovementIDs []int64              `json:"positionMovementIds,omitempty"`
	Warnings            []lt.NegativeHolding `json:"warnings,omitempty"`
}

// Entry returns the replaced fields as the input of a posting. The fields a
// replace keeps are left empty.
func (i *ReplaceJournalEntryInput) Entry() PostJournalEntryInput {
	return PostJournalEntryInput{OccurredAt: i.OccurredAt, Description: i.Description, Metadata: i.Metadata, Postings: i.Postings, TagIDs: i.TagIDs}
}

// Validate checks the command without the database: the entry as a posting
// does, and each movement as a trade, a vest, or a transfer in does.
func (i *ReplaceJournalEntryInput) Validate() error {
	if i.JournalEntryID <= 0 {
		err := errors.New("ID must be greater than 0")
		return internalerrors.ValidationError{Err: err}
	}
	if i.CounterpartyID != nil && !i.UpdateCounterparty {
		return internalerrors.ErrInvalidParameter{Description: "a counterparty is replaced only with UpdateCounterparty set"}
	}
	if i.CounterpartyID != nil && *i.CounterpartyID <= 0 {
		return internalerrors.ErrInvalidParameter{Description: fmt.Sprintf("invalid counterparty id %d", *i.CounterpartyID)}
	}

	entry := i.Entry()
	if err := entry.Validate(); err != nil {
		return err
	}

	for _, m := range i.Movements {
		if !m.Kind.MayHaveJournalEntry() {
			return internalerrors.ErrInvalidParameter{Description: "a movement of a journal entry is a trade, a vest, or a transfer in"}
		}
		if m.FinancialAccountID <= 0 || m.AssetID <= 0 || m.UnitsDelta.IsZero() {
			return internalerrors.ErrInvalidParameter{Description: "a movement requires a financial account, an asset, and units other than zero"}
		}
		if (m.CostBasisAmount == nil) != (m.CostBasisCurrencyID == nil) {
			return internalerrors.ErrInvalidParameter{Description: "cost basis amount and currency must be given together"}
		}
		if m.CostBasisCurrencyID != nil && *m.CostBasisCurrencyID <= 0 {
			return internalerrors.ErrInvalidParameter{Description: "invalid cost basis currency"}
		}
		// The entry books what the units cost, so the basis is that cost; without
		// it the replay would call the holding's basis unknown.
		if m.Kind == model.PositionMovementTransferIn && (!m.UnitsDelta.IsPositive() || m.CostBasisAmount == nil || !m.CostBasisAmount.IsPositive()) {
			return internalerrors.ErrInvalidParameter{Description: "a transfer in of a journal entry adds units, and has the cost the entry books, more than zero, as its basis"}
		}
	}
	return nil
}
