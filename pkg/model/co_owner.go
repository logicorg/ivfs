package model

import (
	"time"

	"github.com/shopspring/decimal"
	"github.com/uptrace/bun"
)

// FinancialAccountCoOwner makes a financial account joint: the counterparty
// owns Share of it, and the person owns what the co-owners leave. The rows of
// an account are written once, when it is opened, and never changed, so every
// entry on the account splits by the same ratio.
type FinancialAccountCoOwner struct {
	bun.BaseModel `bun:"table:account.financial_account_co_owner,alias:fco"`

	// FinancialAccountID is the joint account. Deleting it deletes its co-owners.
	FinancialAccountID int64 `bun:"financial_account_id,pk" json:"financialAccountId"`
	// CounterpartyID is the co-owner, who cannot be deleted while they own a
	// share of an account.
	CounterpartyID int64 `bun:"counterparty_id,pk" json:"counterpartyId"`
	// Share is the fraction of the account the co-owner owns, such as 0.5. It
	// is above 0 and below 1, and an account's shares add up to less than 1.
	Share decimal.Decimal `bun:"share,type:numeric(36,18),notnull" json:"share"`
	// CreatedAt is when the co-owner was recorded.
	CreatedAt time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp" json:"createdAt"`

	// Counterparty is the co-owner, when the query joins it.
	Counterparty *Counterparty `bun:"rel:belongs-to,join:counterparty_id=id" json:"counterparty,omitempty"`
}
