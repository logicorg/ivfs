package journal

import (
	"net/http"
	"testing"
	"time"

	cot "github.com/logicorg/ivfs/finance/common/types/coownertypes"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	coownerswf "github.com/logicorg/ivfs/finance/workflows/ledger/coowners"
	journalwf "github.com/logicorg/ivfs/finance/workflows/ledger/journal"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/logicorg/ivfs/web/api/apitest"
	"github.com/shopspring/decimal"
	"go.temporal.io/sdk/temporal"
)

// TestRetrieve checks that an entry's detail has its counterparty's name and
// its dates besides what the list shows, that an entry without them leaves
// them out, that a posting has its category when it carries one, and that a
// missing entry is a 404.
func TestRetrieve(t *testing.T) {
	day := time.Date(2026, 1, 31, 10, 0, 0, 0, time.UTC)
	cash := &model.LedgerAccount{ID: 100, Name: "Cash", Kind: model.LedgerAccountAsset, CurrencyID: 1}
	salary := &model.LedgerAccount{ID: 300, Name: "Salary", Kind: model.LedgerAccountIncome, CurrencyID: 1}
	postings := []model.Posting{
		{ID: 70, LineNumber: 1, LedgerAccountID: 100, LedgerAccount: cash, Amount: decimal.RequireFromString("2500"), Side: model.PostingDebit},
		{
			ID: 71, LineNumber: 2, LedgerAccountID: 300, LedgerAccount: salary, Amount: decimal.RequireFromString("2500"), Side: model.PostingCredit,
			CategoryID: ptr.Int64(40), Category: &model.Category{ID: 40, Name: "Wages", Kind: model.LedgerAccountIncome},
		},
	}
	postingsBody := `"postings":[` +
		`{"lineNumber":1,"ledgerAccountId":100,"ledgerAccountName":"Cash","kind":"asset","currencyId":1,"amount":"2500","side":"debit"},` +
		`{"lineNumber":2,"ledgerAccountId":300,"ledgerAccountName":"Salary","kind":"income","currencyId":1,"amount":"2500","side":"credit","categoryId":40,"categoryName":"Wages"}]`
	// incomeEntry is an income on the balance of a bank account, which is
	// asked whether it is joint, and incomeBody the response to it up to its
	// transaction.
	incomeEntry := &model.JournalEntry{
		ID: 9, OccurredAt: day, Status: model.JournalEntryPosted, CreatedAt: day,
		Postings: []model.Posting{
			{
				ID: 72, LineNumber: 1, LedgerAccountID: 101, Amount: decimal.RequireFromString("2500"), Side: model.PostingDebit,
				LedgerAccount: &model.LedgerAccount{ID: 101, Name: "Bank", Kind: model.LedgerAccountAsset, CurrencyID: 1, FinancialAccountID: ptr.Int64(10)},
			},
			postings[1],
		},
	}
	incomeBody := `{"id":9,"occurredAt":"2026-01-31T10:00:00Z","status":"posted","flow":"income","postings":[` +
		`{"lineNumber":1,"ledgerAccountId":101,"ledgerAccountName":"Bank","kind":"asset","currencyId":1,"amount":"2500","side":"debit"},` +
		`{"lineNumber":2,"ledgerAccountId":300,"ledgerAccountName":"Salary","kind":"income","currencyId":1,"amount":"2500","side":"credit","categoryId":40,"categoryName":"Wages"}]` +
		`,"tags":[],"createdAt":"2026-01-31T10:00:00Z"`

	apitest.RunCases(t, Register, map[string]apitest.Case{
		"an entry with a counterparty": {
			Method: http.MethodGet, Path: "/api/journal-entries/7",
			Call: &apitest.WorkflowCall{
				Workflow: journalwf.RetrieveJournalEntry,
				Params:   jt.RetrieveJournalEntryParams{ID: 7},
				Result: jt.RetrieveJournalEntryResult{JournalEntry: &model.JournalEntry{
					ID: 7, OccurredAt: day, Description: ptr.NewPtr("January salary"), Status: model.JournalEntryPosted,
					CounterpartyID: ptr.Int64(5), Counterparty: &model.Counterparty{ID: 5, Name: "Acme"},
					PostedAt: ptr.NewPtr(day.Add(time.Hour)), CreatedAt: day.Add(time.Hour), Postings: postings,
					Tags: []model.Tag{{ID: 3, Name: "Reimbursable"}, {ID: 2, Name: "vacation"}},
				}},
			},
			WantStatus: http.StatusOK,
			WantBody: `{"id":7,"occurredAt":"2026-01-31T10:00:00Z","description":"January salary","status":"posted",` + postingsBody +
				`,"tags":[{"id":3,"name":"Reimbursable"},{"id":2,"name":"vacation"}],"counterpartyId":5,"counterpartyName":"Acme","postedAt":"2026-01-31T11:00:00Z","createdAt":"2026-01-31T11:00:00Z"}`,
		},
		"a draft without a counterparty": {
			Method: http.MethodGet, Path: "/api/journal-entries/8",
			Call: &apitest.WorkflowCall{
				Workflow: journalwf.RetrieveJournalEntry,
				Params:   jt.RetrieveJournalEntryParams{ID: 8},
				Result: jt.RetrieveJournalEntryResult{JournalEntry: &model.JournalEntry{
					ID: 8, OccurredAt: day, Status: model.JournalEntryDraft, CreatedAt: day, Postings: postings,
				}},
			},
			WantStatus: http.StatusOK,
			WantBody:   `{"id":8,"occurredAt":"2026-01-31T10:00:00Z","status":"draft",` + postingsBody + `,"tags":[],"createdAt":"2026-01-31T10:00:00Z"}`,
		},
		"an entry a transaction posts": {
			Method: http.MethodGet, Path: "/api/journal-entries/9",
			Calls: []*apitest.WorkflowCall{
				{
					Workflow: journalwf.RetrieveJournalEntry,
					Params:   jt.RetrieveJournalEntryParams{ID: 9},
					Result:   jt.RetrieveJournalEntryResult{JournalEntry: incomeEntry},
				},
				{
					Workflow: coownerswf.ListShareBalances,
					Params:   cot.ListShareBalancesParams{BalanceLedgerAccountID: 101},
					Result:   cot.ListShareBalancesResult{Precision: 2},
				},
			},
			WantStatus: http.StatusOK,
			WantBody: incomeBody + `,"transaction":{"income":{"balanceLedgerAccountId":101,"categoryId":40,` +
				`"amount":"2500","occurredAt":"2026-01-31T10:00:00Z"}}}`,
		},
		"an entry a transaction posts on a joint account, all the person's": {
			Method: http.MethodGet, Path: "/api/journal-entries/9",
			Calls: []*apitest.WorkflowCall{
				{
					Workflow: journalwf.RetrieveJournalEntry,
					Params:   jt.RetrieveJournalEntryParams{ID: 9},
					Result:   jt.RetrieveJournalEntryResult{JournalEntry: incomeEntry},
				},
				{
					Workflow: coownerswf.ListShareBalances,
					Params:   cot.ListShareBalancesParams{BalanceLedgerAccountID: 101},
					Result: cot.ListShareBalancesResult{Precision: 2, ShareBalances: []cot.ShareBalance{
						{LedgerAccountID: 102, CounterpartyID: 62, Share: decimal.RequireFromString("0.5")},
					}},
				},
			},
			WantStatus: http.StatusOK,
			WantBody: incomeBody + `,"transaction":{"income":{"balanceLedgerAccountId":101,"categoryId":40,` +
				`"amount":"2500","occurredAt":"2026-01-31T10:00:00Z","ownedByMe":true}}}`,
		},
		"an entry that does not exist": {
			Method: http.MethodGet, Path: "/api/journal-entries/99",
			Call: &apitest.WorkflowCall{
				Workflow: journalwf.RetrieveJournalEntry,
				Params:   jt.RetrieveJournalEntryParams{ID: 99},
				Err:      temporal.NewApplicationError("resource JournalEntry not found with ID: 99", "ErrNotFound"),
			},
			WantStatus: http.StatusNotFound,
			WantBody:   apitest.Problem(http.StatusNotFound, "resource JournalEntry not found with ID: 99"),
		},
		"an id that is not one": {
			Method: http.MethodGet, Path: "/api/journal-entries/0", WantStatus: http.StatusUnprocessableEntity,
		},
	})
}
