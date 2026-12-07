package transactiontypes

import (
	errs "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

// validateExpenseOwner checks an expense's owner, and its category or lines
// unless a co-owner owns it.
func validateExpenseOwner(ownedByMe bool, coOwnerID, categoryID int64, amount decimal.Decimal, lines []Split) error {
	if err := validateOwner(ownedByMe, coOwnerID, categoryID, lines); err != nil {
		return err
	}
	if coOwnerID != 0 {
		return nil
	}
	return validateLines(categoryID, amount, lines)
}

// validateIncomeOwner checks an income's owner, and that it names its category
// unless a co-owner owns it.
func validateIncomeOwner(ownedByMe bool, coOwnerID, categoryID int64) error {
	if err := validateOwner(ownedByMe, coOwnerID, categoryID, nil); err != nil {
		return err
	}
	if coOwnerID == 0 && categoryID == 0 {
		return errs.ErrInvalidParameter{Description: "an income names the categoryId it comes from"}
	}
	return nil
}

// validateOwner checks whose an expense or income is against what it names.
// One owned by a co-owner is theirs alone, the way their deposit or their
// withdrawal is, so it is no expense or income of the person's and takes no
// category or lines. Whether the co-owner is one of the balance's account is
// checked when it is recorded.
func validateOwner(ownedByMe bool, coOwnerID, categoryID int64, lines []Split) error {
	if coOwnerID == 0 {
		return nil
	}
	if ownedByMe {
		return errs.ErrInvalidParameter{Description: "an amount is the person's or a co-owner's, not both; set ownedByMe or ownedByCoOwnerId"}
	}
	if categoryID != 0 || len(lines) > 0 {
		return errs.ErrInvalidParameter{Description: "an amount owned by a co-owner is not the person's expense or income; omit categoryId and lines"}
	}
	return nil
}
