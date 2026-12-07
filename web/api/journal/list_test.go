package journal

import (
	"net/http"
	"testing"
	"time"

	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	journalwf "github.com/logicorg/ivfs/finance/workflows/ledger/journal"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/logicorg/ivfs/web/api/apitest"
	"github.com/shopspring/decimal"
	"go.temporal.io/sdk/temporal"
)

// TestList checks that each filter and the cursor reach ListJournalEntries,
// that the next page's cursor goes back as after, that each entry has its
// counterparty, its flow, and its postings with their accounts' names and their
// categories, a co-owner's share balance marked with the co-owner, and that a
// cursor the API did not return, an unknown flow, or an
// entry without its counterparty, its postings' accounts or their categories,
// is refused.
func TestList(t *testing.T) {
	day := time.Date(2026, 1, 31, 10, 0, 0, 0, time.UTC)
	cash := &model.LedgerAccount{ID: 100, Name: "Cash", Kind: model.LedgerAccountAsset, CurrencyID: 1, FinancialAccountID: ptr.Int64(10)}
	groceries := &model.LedgerAccount{ID: 200, Name: "Groceries", Kind: model.LedgerAccountExpense, CurrencyID: 1}
	shopping := model.JournalEntry{
		ID: 7, OccurredAt: day, Description: ptr.NewPtr("Supermarket"), ExternalID: ptr.NewPtr("bank-42"),
		Status: model.JournalEntryPosted, CounterpartyID: ptr.Int64(5), Counterparty: &model.Counterparty{ID: 5, Name: "Tesco"},
		Postings: []model.Posting{
			{
				ID: 70, LineNumber: 1, LedgerAccountID: 200, LedgerAccount: groceries, Amount: decimal.RequireFromString("12345678901234.56"), Side: model.PostingDebit,
				CategoryID: ptr.Int64(40), Category: &model.Category{ID: 40, Name: "Food", Kind: model.LedgerAccountExpense},
			},
			{ID: 71, LineNumber: 2, LedgerAccountID: 100, LedgerAccount: cash, Amount: decimal.RequireFromString("12345678901234.56"), Side: model.PostingCredit},
		},
	}
	refund := model.JournalEntry{
		ID: 8, OccurredAt: day.Add(time.Hour), Status: model.JournalEntryPosted,
		Postings: []model.Posting{
			{ID: 80, LineNumber: 1, LedgerAccountID: 200, LedgerAccount: groceries, Amount: decimal.RequireFromString("1.5"), Side: model.PostingCredit},
			{ID: 81, LineNumber: 2, LedgerAccountID: 100, LedgerAccount: cash, Amount: decimal.RequireFromString("1.5"), Side: model.PostingDebit},
		},
	}
	annasShare := &model.LedgerAccount{
		ID: 101, Name: "Share: Anna", Kind: model.LedgerAccountLiability, CurrencyID: 1, FinancialAccountID: ptr.Int64(10), CounterpartyID: ptr.Int64(4),
	}
	food := &model.Category{ID: 40, Name: "Food", Kind: model.LedgerAccountExpense}
	shared := model.JournalEntry{
		ID: 9, OccurredAt: day, Status: model.JournalEntryPosted,
		Postings: []model.Posting{
			{ID: 90, LineNumber: 1, LedgerAccountID: 200, LedgerAccount: groceries, Amount: decimal.RequireFromString("5"), Side: model.PostingDebit, CategoryID: ptr.Int64(40), Category: food},
			{ID: 91, LineNumber: 2, LedgerAccountID: 101, LedgerAccount: annasShare, Amount: decimal.RequireFromString("5"), Side: model.PostingDebit, CategoryID: ptr.Int64(40), Category: food},
			{ID: 92, LineNumber: 3, LedgerAccountID: 100, LedgerAccount: cash, Amount: decimal.RequireFromString("10"), Side: model.PostingCredit},
		},
	}
	shoppingBody := `{"id":7,"occurredAt":"2026-01-31T10:00:00Z","description":"Supermarket","externalId":"bank-42","status":"posted",` +
		`"counterpartyId":5,"counterpartyName":"Tesco","flow":"expense","postings":[` +
		`{"lineNumber":1,"ledgerAccountId":200,"ledgerAccountName":"Groceries","kind":"expense","currencyId":1,"amount":"12345678901234.56","side":"debit","categoryId":40,"categoryName":"Food"},` +
		`{"lineNumber":2,"ledgerAccountId":100,"ledgerAccountName":"Cash","kind":"asset","currencyId":1,"amount":"12345678901234.56","side":"credit"}],"tags":[]}`
	refundBody := `{"id":8,"occurredAt":"2026-01-31T11:00:00Z","status":"posted","flow":"expense","postings":[` +
		`{"lineNumber":1,"ledgerAccountId":200,"ledgerAccountName":"Groceries","kind":"expense","currencyId":1,"amount":"1.5","side":"credit"},` +
		`{"lineNumber":2,"ledgerAccountId":100,"ledgerAccountName":"Cash","kind":"asset","currencyId":1,"amount":"1.5","side":"debit"}],"tags":[]}`

	apitest.RunCases(t, Register, map[string]apitest.Case{
		"an account's posted entries, newest first": {
			Method: http.MethodGet, Path: "/api/journal-entries?ledgerAccountId=100&status=posted&descending=true&limit=2",
			Call: &apitest.WorkflowCall{
				Workflow: journalwf.ListJournalEntries,
				Params: jt.ListJournalEntriesParams{
					LedgerAccountID: 100, Statuses: []model.JournalEntryStatus{model.JournalEntryPosted}, Descending: true, Limit: 2,
				},
				Result: jt.ListJournalEntriesResult{
					Entries: []model.JournalEntry{refund, shopping}, Next: &jt.JournalEntryCursor{OccurredAt: day, ID: 7},
				},
			},
			WantStatus: http.StatusOK,
			WantBody:   `{"entries":[` + refundBody + `,` + shoppingBody + `],"next":"2026-01-31T10:00:00Z_7"}`,
		},
		"the next page": {
			Method: http.MethodGet, Path: "/api/journal-entries?ledgerAccountId=100&after=2026-01-31T10:00:00Z_7",
			Call: &apitest.WorkflowCall{
				Workflow: journalwf.ListJournalEntries,
				Params: jt.ListJournalEntriesParams{
					LedgerAccountID: 100, After: &jt.JournalEntryCursor{OccurredAt: day, ID: 7},
				},
				Result: jt.ListJournalEntriesResult{Entries: []model.JournalEntry{shopping}},
			},
			WantStatus: http.StatusOK, WantBody: `{"entries":[` + shoppingBody + `]}`,
		},
		"the entries of several categories": {
			Method: http.MethodGet, Path: "/api/journal-entries?categoryId=40&categoryId=41",
			Call: &apitest.WorkflowCall{
				Workflow: journalwf.ListJournalEntries,
				Params:   jt.ListJournalEntriesParams{CategoryIDs: []int64{40, 41}},
				Result:   jt.ListJournalEntriesResult{Entries: []model.JournalEntry{shopping}},
			},
			WantStatus: http.StatusOK, WantBody: `{"entries":[` + shoppingBody + `]}`,
		},
		"every entry, in a date range and several states": {
			Method: http.MethodGet,
			Path:   "/api/journal-entries?from=2026-01-01T00:00:00Z&to=2026-02-01T00:00:00Z&status=draft&status=posted",
			Call: &apitest.WorkflowCall{
				Workflow: journalwf.ListJournalEntries,
				Params: jt.ListJournalEntriesParams{
					Statuses: []model.JournalEntryStatus{model.JournalEntryDraft, model.JournalEntryPosted},
					From:     time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
				},
				Result: jt.ListJournalEntriesResult{},
			},
			WantStatus: http.StatusOK, WantBody: `{"entries":[]}`,
		},
		"a counterparty's entries": {
			Method: http.MethodGet, Path: "/api/journal-entries?counterpartyId=5",
			Call: &apitest.WorkflowCall{
				Workflow: journalwf.ListJournalEntries,
				Params:   jt.ListJournalEntriesParams{CounterpartyID: 5},
				Result:   jt.ListJournalEntriesResult{},
			},
			WantStatus: http.StatusOK, WantBody: `{"entries":[]}`,
		},
		"a search, several tags and a flow": {
			Method: http.MethodGet, Path: "/api/journal-entries?q=50%25%20off&tagId=3&tagId=4&flow=expense",
			Call: &apitest.WorkflowCall{
				Workflow: journalwf.ListJournalEntries,
				Params:   jt.ListJournalEntriesParams{Query: "50% off", TagIDs: []int64{3, 4}, Flow: model.JournalEntryFlowExpense},
				Result:   jt.ListJournalEntriesResult{Entries: []model.JournalEntry{shopping}},
			},
			WantStatus: http.StatusOK, WantBody: `{"entries":[` + shoppingBody + `]}`,
		},
		"a shared expense on a joint account, its co-owner's part marked": {
			Method: http.MethodGet, Path: "/api/journal-entries",
			Call: &apitest.WorkflowCall{
				Workflow: journalwf.ListJournalEntries, Params: jt.ListJournalEntriesParams{},
				Result: jt.ListJournalEntriesResult{Entries: []model.JournalEntry{shared}},
			},
			WantStatus: http.StatusOK,
			WantBody: `{"entries":[{"id":9,"occurredAt":"2026-01-31T10:00:00Z","status":"posted","flow":"expense","postings":[` +
				`{"lineNumber":1,"ledgerAccountId":200,"ledgerAccountName":"Groceries","kind":"expense","currencyId":1,"amount":"5","side":"debit","categoryId":40,"categoryName":"Food"},` +
				`{"lineNumber":2,"ledgerAccountId":101,"ledgerAccountName":"Share: Anna","kind":"liability","currencyId":1,"amount":"5","side":"debit","categoryId":40,"categoryName":"Food","coOwnerId":4},` +
				`{"lineNumber":3,"ledgerAccountId":100,"ledgerAccountName":"Cash","kind":"asset","currencyId":1,"amount":"10","side":"credit"}],"tags":[]}]}`,
		},
		"a range the workflow refuses": {
			Method: http.MethodGet, Path: "/api/journal-entries?from=2026-02-01T00:00:00Z&to=2026-01-01T00:00:00Z",
			Call: &apitest.WorkflowCall{
				Workflow: journalwf.ListJournalEntries,
				Params: jt.ListJournalEntriesParams{
					From: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
				},
				Err: temporal.NewApplicationError("the end of the date range must be after its start", "ErrInvalidParameter"),
			},
			WantStatus: http.StatusUnprocessableEntity,
			WantBody:   apitest.Problem(http.StatusUnprocessableEntity, "the end of the date range must be after its start"),
		},
		"an entry without its postings' accounts": {
			Method: http.MethodGet, Path: "/api/journal-entries",
			Call: &apitest.WorkflowCall{
				Workflow: journalwf.ListJournalEntries,
				Params:   jt.ListJournalEntriesParams{},
				Result: jt.ListJournalEntriesResult{Entries: []model.JournalEntry{{
					ID: 9, OccurredAt: day, Status: model.JournalEntryPosted,
					Postings: []model.Posting{{ID: 90, LineNumber: 1, LedgerAccountID: 100, Side: model.PostingDebit}},
				}}},
			},
			WantStatus: http.StatusInternalServerError,
		},
		"an entry without its posting's category": {
			Method: http.MethodGet, Path: "/api/journal-entries",
			Call: &apitest.WorkflowCall{
				Workflow: journalwf.ListJournalEntries,
				Params:   jt.ListJournalEntriesParams{},
				Result: jt.ListJournalEntriesResult{Entries: []model.JournalEntry{{
					ID: 9, OccurredAt: day, Status: model.JournalEntryPosted,
					Postings: []model.Posting{{ID: 90, LineNumber: 1, LedgerAccountID: 200, LedgerAccount: groceries, Side: model.PostingDebit, CategoryID: ptr.Int64(40)}},
				}}},
			},
			WantStatus: http.StatusInternalServerError,
		},
		"an entry without its counterparty": {
			Method: http.MethodGet, Path: "/api/journal-entries",
			Call: &apitest.WorkflowCall{
				Workflow: journalwf.ListJournalEntries,
				Params:   jt.ListJournalEntriesParams{},
				Result: jt.ListJournalEntriesResult{Entries: []model.JournalEntry{{
					ID: 9, OccurredAt: day, Status: model.JournalEntryPosted, CounterpartyID: ptr.Int64(5),
				}}},
			},
			WantStatus: http.StatusInternalServerError,
		},
		"a flow that does not exist": {
			Method: http.MethodGet, Path: "/api/journal-entries?flow=refund", WantStatus: http.StatusUnprocessableEntity,
		},
		"an after the API did not return": {
			Method: http.MethodGet, Path: "/api/journal-entries?after=yesterday", WantStatus: http.StatusUnprocessableEntity,
		},
		"a state that does not exist": {
			Method: http.MethodGet, Path: "/api/journal-entries?status=archived", WantStatus: http.StatusUnprocessableEntity,
		},
		"a page that is too large": {
			Method: http.MethodGet, Path: "/api/journal-entries?limit=501", WantStatus: http.StatusUnprocessableEntity,
		},
		"an account id that is not one": {
			Method: http.MethodGet, Path: "/api/journal-entries?ledgerAccountId=0", WantStatus: http.StatusUnprocessableEntity,
		},
		"a counterparty id that is not one": {
			Method: http.MethodGet, Path: "/api/journal-entries?counterpartyId=0", WantStatus: http.StatusUnprocessableEntity,
		},
	})
}
