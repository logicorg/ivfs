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
		if err := ValidateShare(fmt.Sprintf("counterparty %d", coOwner.CounterpartyID), coOwner.Share); err != nil {
			return err
		}
		total = total.Add(coOwner.Share)
	}
	return ValidateTotal(total)
}

// ValidateShare checks one co-owner's share, who naming them in the error.
func ValidateShare(who string, share decimal.Decimal) error {
	if !share.IsPositive() || share.GreaterThanOrEqual(decimal.NewFromInt(1)) {
		return internalerrors.ErrInvalidParameter{Description: fmt.Sprintf("share %s of %s must be above 0 and below 1", share, who)}
	}
	if share.Exponent() < -shareDecimals {
		return internalerrors.ErrInvalidParameter{Description: fmt.Sprintf("share %s of %s has more than %d decimals", share, who, shareDecimals)}
	}
	return nil
}

// ValidateTotal checks that the co-owners' shares together leave the person
// one.
func ValidateTotal(total decimal.Decimal) error {
	if total.GreaterThanOrEqual(decimal.NewFromInt(1)) {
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

// ListShareBalancesParams names the balance an amount is split from.
type ListShareBalancesParams struct {
	// BalanceLedgerAccountID is the balance, a ledger account.
	BalanceLedgerAccountID int64 `json:"balanceLedgerAccountId"`
}

// Validate checks that the params name a balance.
func (p *ListShareBalancesParams) Validate() error {
	if p.BalanceLedgerAccountID <= 0 {
		return internalerrors.ErrMissingRequiredParameter{Parameters: []string{"BalanceLedgerAccountID"}}
	}
	return nil
}

// ShareBalance is a co-owner's share balance, with the share of the account
// they own.
type ShareBalance struct {
	// LedgerAccountID is the share balance.
	LedgerAccountID int64 `json:"ledgerAccountId"`
	// CounterpartyID is the co-owner whose share balance it is.
	CounterpartyID int64 `json:"counterpartyId"`
	// Share is the fraction of the account the co-owner owns.
	Share decimal.Decimal `json:"share"`
}

// ListShareBalancesResult holds what an amount on a balance is split onto.
type ListShareBalancesResult struct {
	// ShareBalances are ordered by co-owner name, none when an amount on the
	// balance is not split.
	ShareBalances []ShareBalance `json:"shareBalances"`
	// Precision is the number of decimals of the balance's currency, to which
	// each co-owner's part is rounded.
	Precision int32 `json:"precision"`
}
