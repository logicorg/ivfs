// Package transactions records and corrects the movements a person thinks in,
// an expense, an income, or a transfer, as one balanced journal entry each,
// deciding the sides in code (ADR 0008).
package transactions

import (
	"fmt"
	"slices"
	"time"

	act "github.com/logicorg/ivfs/finance/common/types/accounttypes"
	cpt "github.com/logicorg/ivfs/finance/common/types/counterpartytypes"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	tt "github.com/logicorg/ivfs/finance/common/types/transactiontypes"
	ledgeraccountswf "github.com/logicorg/ivfs/finance/workflows/ledger/accounts"
	categorieswf "github.com/logicorg/ivfs/finance/workflows/ledger/categories"
	counterpartieswf "github.com/logicorg/ivfs/finance/workflows/ledger/counterparties"
	journalwf "github.com/logicorg/ivfs/finance/workflows/ledger/journal"
	internalerrors "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/shopspring/decimal"
	"go.temporal.io/sdk/workflow"
)

// movement is money leaving one ledger account and reaching another, the one
// rule the three transactions share.
type movement struct {
	// kind prefixes the idempotency key, so the same key sent for two kinds
	// of transaction cannot return the other's entry.
	kind           string
	idempotencyKey string
	from, to       int64
	// fromCategory and toCategory classify the posting of that side, which is
	// then on "Income" or "Expenses". Zero is no category.
	fromCategory, toCategory int64
	// splits are booked besides to and from, out of amount: to receives what
	// the debits leave of it, and from gives what the credits leave.
	splits      []split
	amount      decimal.Decimal
	occurredAt  time.Time
	description string
	tagIDs      []int64
	// counterpartyID is who was paid, or who paid, nil for none. Only an expense
	// and an income carry one; a transfer is between the person's own
	// balances.
	counterpartyID *int64
}

// split is part of a movement's amount booked on an account of its own, under
// a category or none.
type split struct {
	account, category int64
	amount            decimal.Decimal
	// side is debit for a part taken out of what to receives, and credit for
	// one taken out of what from gives.
	side model.PostingSide
}

// retrieveLedgerAccounts retrieves the given ledger accounts concurrently.
func retrieveLedgerAccounts(ctx workflow.Context, ids ...int64) ([]*model.LedgerAccount, error) {
	futures := make([]workflow.ChildWorkflowFuture, len(ids))
	for i, id := range ids {
		futures[i] = workflow.ExecuteChildWorkflow(ctx, ledgeraccountswf.RetrieveLedgerAccount, act.RetrieveLedgerAccountParams{ID: id})
	}

	accounts := make([]*model.LedgerAccount, len(ids))
	for i, future := range futures {
		var result act.RetrieveLedgerAccountResult
		if err := future.Get(ctx, &result); err != nil {
			return nil, fmt.Errorf("retrieve ledger account %d: %w", ids[i], err)
		}
		accounts[i] = result.LedgerAccount
	}
	return accounts, nil
}

// checkBalance fails unless the account is a balance: an asset or liability
// of a financial account. The shared "Opening balances" and "FX clearing"
// accounts belong to none, so they are not balances.
func checkBalance(account *model.LedgerAccount) error {
	isBalanceKind := account.Kind == model.LedgerAccountAsset || account.Kind == model.LedgerAccountLiability
	if !isBalanceKind || account.FinancialAccountID == nil {
		return internalerrors.ErrInvalidParameter{
			Description: fmt.Sprintf("%q is not a balance: a balance is an asset or liability of a financial account", account.Name),
		}
	}
	return nil
}

// categorized checks the two things an expense and an income name, a balance
// and a category of the kind, and returns the balance with the shared account
// of that kind in the balance's currency, where the category's side is
// booked.
func categorized(ctx workflow.Context, balanceID, categoryID int64, kind model.LedgerAccountKind) (*model.LedgerAccount, int64, error) {
	accounts, err := retrieveLedgerAccounts(ctx, balanceID)
	if err != nil {
		return nil, 0, err
	}
	balance := accounts[0]
	if err := checkBalance(balance); err != nil {
		return nil, 0, err
	}

	account, err := categorieswf.CategoryAccount(ctx, categoryID, kind, balance.CurrencyID)
	if err != nil {
		return nil, 0, err
	}
	return balance, account, nil
}

// entry is the movement as one journal entry, crediting the account the money
// leaves and debiting the one it reaches, and booking each split. A posting of
// nothing, which a co-owner's part can round to, is left out.
func (m movement) entry() jt.PostJournalEntryInput {
	reaching, leaving := m.amount, m.amount
	var debits, credits []jt.PostingInput
	for _, split := range m.splits {
		posting := jt.PostingInput{LedgerAccountID: split.account, Amount: split.amount, Side: split.side, CategoryID: categoryOf(split.category)}
		if split.side == model.PostingCredit {
			leaving = leaving.Sub(split.amount)
			credits = append(credits, posting)
		} else {
			reaching = reaching.Sub(split.amount)
			debits = append(debits, posting)
		}
	}

	postings := []jt.PostingInput{{LedgerAccountID: m.to, Amount: reaching, Side: model.PostingDebit, CategoryID: categoryOf(m.toCategory)}}
	postings = append(postings, debits...)
	postings = append(postings, jt.PostingInput{LedgerAccountID: m.from, Amount: leaving, Side: model.PostingCredit, CategoryID: categoryOf(m.fromCategory)})
	postings = append(postings, credits...)
	postings = slices.DeleteFunc(postings, func(posting jt.PostingInput) bool { return posting.Amount.IsZero() })
	input := jt.PostJournalEntryInput{
		IdempotencyKey: m.kind + ":" + m.idempotencyKey,
		OccurredAt:     m.occurredAt,
		TagIDs:         m.tagIDs,
		CounterpartyID: m.counterpartyID,
		Postings:       postings,
	}
	if m.description != "" {
		input.Description = &m.description
	}
	return input
}

// categoryOf is the category of a posting, none when id is zero.
func categoryOf(id int64) *int64 {
	if id == 0 {
		return nil
	}
	return &id
}

// post posts the movement as one entry. A closed or unknown account fails
// here, inside the transaction that posts.
func post(ctx workflow.Context, m movement) (*tt.RecordResult, error) {
	var result jt.PostJournalEntryResult
	if err := workflow.ExecuteChildWorkflow(ctx, journalwf.PostJournalEntry, m.entry()).Get(ctx, &result); err != nil {
		return nil, fmt.Errorf("post %s: %w", m.kind, err)
	}
	return &tt.RecordResult{JournalEntryID: result.JournalEntryID}, nil
}

// replace makes the journal entry what entry states: its date, description,
// metadata, postings, and tags, with no position movements, and, when
// updateCounterparty is set, its counterparty, none clearing it. A transfer
// leaves it unset, as it carries none and would otherwise clear the one the
// entry has. The entry keeps its own key, so the one in entry is not
// used. An unknown entry, or an account it may not move onto, fails here,
// inside the transaction that replaces.
func replace(ctx workflow.Context, journalEntryID int64, kind string, entry jt.PostJournalEntryInput, updateCounterparty bool) (*tt.UpdateResult, error) {
	input := jt.ReplaceJournalEntryInput{
		JournalEntryID: journalEntryID,
		OccurredAt:     entry.OccurredAt,
		Description:    entry.Description,
		Metadata:       entry.Metadata,
		Postings:       entry.Postings,
		TagIDs:         entry.TagIDs,
	}
	if updateCounterparty {
		input.CounterpartyID, input.UpdateCounterparty = entry.CounterpartyID, true
	}

	var result jt.ReplaceJournalEntryResult
	if err := workflow.ExecuteChildWorkflow(ctx, journalwf.ReplaceJournalEntry, input).Get(ctx, &result); err != nil {
		return nil, fmt.Errorf("update %s: %w", kind, err)
	}
	return &tt.UpdateResult{JournalEntryID: result.JournalEntryID, Warnings: result.Warnings}, nil
}

// expenseSplits returns the lines or the charges as splits on "Expenses" in the
// currency the money leaves in, each checked to be an expense category.
func expenseSplits(ctx workflow.Context, splits []tt.Split, currencyID int64) ([]split, error) {
	resolved := make([]split, len(splits))
	for i, s := range splits {
		account, err := categorieswf.CategoryAccount(ctx, s.CategoryID, model.LedgerAccountExpense, currencyID)
		if err != nil {
			return nil, err
		}
		resolved[i] = split{account: account, category: s.CategoryID, amount: s.Amount, side: model.PostingDebit}
	}
	return resolved, nil
}

// counterpartyOf returns the counterparty with the given name, creating it
// when none has it yet, and nil for no name. It runs once the rest
// of the transaction is checked, so a refused one creates nothing; one whose
// posting then fails leaves a counterparty the next attempt retrieves.
func counterpartyOf(ctx workflow.Context, name string) (*int64, error) {
	if name == "" {
		return nil, nil
	}
	var result cpt.CreateCounterpartyResult
	if err := workflow.ExecuteChildWorkflow(ctx, counterpartieswf.CreateCounterparty, cpt.CreateCounterpartyInput{Name: name}).Get(ctx, &result); err != nil {
		return nil, fmt.Errorf("counterparty %q: %w", name, err)
	}
	return &result.CounterpartyID, nil
}
