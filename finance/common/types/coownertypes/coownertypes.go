// Package coownertypes holds the inputs and results of the co-owner
// activities and workflows.
package coownertypes

import (
	"fmt"

	internalerrors "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/shopspring/decimal"
)

// shareDecimals is how many decimals the share column keeps. A share with
// more would be rounded on insert, and could round up to a ratio the database
// refuses.
const shareDecimals = 18

// CoOwner is one co-owner of a joint account, as a caller gives it.
type CoOwner struct {
	// CounterpartyID is who co-owns the account.
	CounterpartyID int64 `json:"counterpartyId"`
	// Share is the fraction of the account they own, such as 0.5.
	Share decimal.Decimal `json:"share"`
}

// CreateCoOwnersInput makes a financial account joint.
type CreateCoOwnersInput struct {
	// FinancialAccountID is the account to make joint.
	FinancialAccountID int64 `json:"financialAccountId"`
	// CoOwners are everyone who owns a share of it besides the person.
	CoOwners []CoOwner `json:"coOwners"`
}

// Validate checks the ratio before the database does, so that a caller gets
// a non-retryable error that says what to fix.
func (i *CreateCoOwnersInput) Validate() error {
	var missing []string
	if i.FinancialAccountID <= 0 {
		missing = append(missing, "FinancialAccountID")
	}
	if len(i.CoOwners) == 0 {
		missing = append(missing, "CoOwners")
	}
	if len(missing) > 0 {
		return internalerrors.ErrMissingRequiredParameter{Parameters: missing}
	}

	one := decimal.NewFromInt(1)
	seen := make(map[int64]bool, len(i.CoOwners))
	total := decimal.Zero
	for _, coOwner := range i.CoOwners {
		if coOwner.CounterpartyID <= 0 {
			return internalerrors.ErrMissingRequiredParameter{Parameters: []string{"CoOwners.CounterpartyID"}}
		}
		if seen[coOwner.CounterpartyID] {
			return internalerrors.ErrInvalidParameter{Description: fmt.Sprintf("counterparty %d is a co-owner twice: give each co-owner once", coOwner.CounterpartyID)}
		}
		seen[coOwner.CounterpartyID] = true
		if !coOwner.Share.IsPositive() || coOwner.Share.GreaterThanOrEqual(one) {
			return internalerrors.ErrInvalidParameter{Description: fmt.Sprintf("share %s of counterparty %d must be above 0 and below 1", coOwner.Share, coOwner.CounterpartyID)}
		}
		if coOwner.Share.Exponent() < -shareDecimals {
			return internalerrors.ErrInvalidParameter{Description: fmt.Sprintf("share %s of counterparty %d has more than %d decimals", coOwner.Share, coOwner.CounterpartyID, shareDecimals)}
		}
		total = total.Add(coOwner.Share)
	}
	if total.GreaterThanOrEqual(one) {
		return internalerrors.ErrInvalidParameter{Description: fmt.Sprintf("co-owners own %s of the account together: it must be below 1, leaving the person a share", total)}
	}
	return nil
}

// CreateCoOwnersResult holds the co-owners of the account, which are the
// existing ones when it already had some.
type CreateCoOwnersResult struct {
	// CoOwners are ordered by counterparty name, with the counterparty joined.
	CoOwners []model.FinancialAccountCoOwner `json:"coOwners"`
}

// ListCoOwnersParams names the account whose co-owners to list.
type ListCoOwnersParams struct {
	// FinancialAccountID is the account.
	FinancialAccountID int64 `json:"financialAccountId"`
}

// Validate checks that the params name an account.
func (p *ListCoOwnersParams) Validate() error {
	if p.FinancialAccountID <= 0 {
		return internalerrors.ErrMissingRequiredParameter{Parameters: []string{"FinancialAccountID"}}
	}
	return nil
}

// ListCoOwnersResult holds the co-owners of an account, none when it is not
// joint.
type ListCoOwnersResult struct {
	// CoOwners are ordered by counterparty name, with the counterparty joined.
	CoOwners []model.FinancialAccountCoOwner `json:"coOwners"`
}
