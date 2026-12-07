package transactions

import (
	"net/http"
	"testing"
	"time"

	tt "github.com/logicorg/ivfs/finance/common/types/transactiontypes"
	transactionswf "github.com/logicorg/ivfs/finance/workflows/facade/transactions"
	"github.com/logicorg/ivfs/web/api/apitest"
	"github.com/shopspring/decimal"
	"go.temporal.io/sdk/temporal"
)

// TestRecordExpense checks that the form is passed to RecordExpense with its
// amount exact (12.50 arrives as 12.5) and its note only when given, that the
// entry's id is returned, that a refusal keeps its status, and that a form
// Huma rejects runs no workflow.
func TestRecordExpense(t *testing.T) {
	const form = `{"idempotencyKey":"9c1e","balanceLedgerAccountId":100,"categoryId":200,` +
		`"amount":"12.50","occurredAt":"2026-10-03T10:00:00Z"`
	groceries := tt.RecordExpenseInput{
		IdempotencyKey: "9c1e", BalanceLedgerAccountID: 100, CategoryID: 200,
		Amount: decimal.RequireFromString("12.5"), OccurredAt: time.Date(2026, 10, 3, 10, 0, 0, 0, time.UTC),
	}
	withNote := groceries
	withNote.Description = "weekly shop"
	withTags := groceries
	withTags.TagIDs = []int64{3, 4}
	withCounterparty := groceries
	withCounterparty.Counterparty = "Esselunga"
	blankCounterparty := groceries
	blankCounterparty.Counterparty = "  "
	withLines := groceries
	withLines.CategoryID, withLines.Lines = 0, []tt.Split{
		{CategoryID: 200, Amount: decimal.NewFromInt(10)}, {CategoryID: 201, Amount: decimal.RequireFromString("2.5")},
	}
	withdrawal := groceries
	withdrawal.CategoryID, withdrawal.OwnedByCoOwnerID = 0, 63
	mine := groceries
	mine.OwnedByMe = true
	record := func(params tt.RecordExpenseInput, err error) *apitest.WorkflowCall {
		call := &apitest.WorkflowCall{Workflow: transactionswf.RecordExpense, Params: params, Err: err}
		if err == nil {
			call.Result = tt.RecordResult{JournalEntryID: 42}
		}
		return call
	}

	apitest.RunCases(t, Register, map[string]apitest.Case{
		"record an expense": {
			Method: http.MethodPost, Path: "/api/transactions/expenses", Body: form + `}`,
			Call:       record(groceries, nil),
			WantStatus: http.StatusOK, WantBody: `{"journalEntryId":42}`,
		},
		"owned by a co-owner": {
			Method: http.MethodPost, Path: "/api/transactions/expenses",
			Body:       `{"idempotencyKey":"9c1e","balanceLedgerAccountId":100,"amount":"12.50","occurredAt":"2026-10-03T10:00:00Z","ownedByCoOwnerId":63}`,
			Call:       record(withdrawal, nil),
			WantStatus: http.StatusOK, WantBody: `{"journalEntryId":42}`,
		},
		"owned by the person": {
			Method: http.MethodPost, Path: "/api/transactions/expenses", Body: form + `,"ownedByMe":true}`,
			Call:       record(mine, nil),
			WantStatus: http.StatusOK, WantBody: `{"journalEntryId":42}`,
		},
		"with a note": {
			Method: http.MethodPost, Path: "/api/transactions/expenses", Body: form + `,"description":"weekly shop"}`,
			Call:       record(withNote, nil),
			WantStatus: http.StatusOK, WantBody: `{"journalEntryId":42}`,
		},
		"with tags": {
			Method: http.MethodPost, Path: "/api/transactions/expenses", Body: form + `,"tagIds":[3,4]}`,
			Call:       record(withTags, nil),
			WantStatus: http.StatusOK, WantBody: `{"journalEntryId":42}`,
		},
		"with a counterparty": {
			Method: http.MethodPost, Path: "/api/transactions/expenses", Body: form + `,"counterparty":"Esselunga"}`,
			Call:       record(withCounterparty, nil),
			WantStatus: http.StatusOK, WantBody: `{"journalEntryId":42}`,
		},
		"a blank counterparty": {
			Method: http.MethodPost, Path: "/api/transactions/expenses", Body: form + `,"counterparty":"  "}`,
			Call: record(blankCounterparty, temporal.NewApplicationError(
				"the counterparty is blank: give its name, or omit it for none", "ErrInvalidParameter")),
			WantStatus: http.StatusUnprocessableEntity,
			WantBody:   apitest.Problem(http.StatusUnprocessableEntity, "the counterparty is blank: give its name, or omit it for none"),
		},
		"with lines": {
			Method: http.MethodPost, Path: "/api/transactions/expenses",
			Body: `{"idempotencyKey":"9c1e","balanceLedgerAccountId":100,"amount":"12.50","occurredAt":"2026-10-03T10:00:00Z",` +
				`"lines":[{"categoryId":200,"amount":"10"},{"categoryId":201,"amount":"2.50"}]}`,
			Call:       record(withLines, nil),
			WantStatus: http.StatusOK, WantBody: `{"journalEntryId":42}`,
		},
		"a line that is not a decimal": {
			Method: http.MethodPost, Path: "/api/transactions/expenses",
			Body: `{"idempotencyKey":"9c1e","balanceLedgerAccountId":100,"amount":"12.50","occurredAt":"2026-10-03T10:00:00Z",` +
				`"lines":[{"categoryId":200,"amount":"ten"}]}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
		"a category of the wrong kind": {
			Method: http.MethodPost, Path: "/api/transactions/expenses", Body: form + `}`,
			Call: record(groceries, temporal.NewApplicationError(
				`"Salary" is an income category, not an expense one`, "ErrInvalidParameter")),
			WantStatus: http.StatusUnprocessableEntity,
			WantBody:   apitest.Problem(http.StatusUnprocessableEntity, `"Salary" is an income category, not an expense one`),
		},
		"an unknown account": {
			Method: http.MethodPost, Path: "/api/transactions/expenses", Body: form + `}`,
			Call:       record(groceries, apitest.ChildWorkflowError("ErrNotFound", "resource LedgerAccount not found with ID: 100")),
			WantStatus: http.StatusNotFound,
			WantBody:   apitest.Problem(http.StatusNotFound, "resource LedgerAccount not found with ID: 100"),
		},
		"a closed account": {
			Method: http.MethodPost, Path: "/api/transactions/expenses", Body: form + `}`,
			Call:       record(groceries, apitest.ChildWorkflowError("ErrResourceClosed", "resource LedgerAccount is closed")),
			WantStatus: http.StatusConflict,
			WantBody:   apitest.Problem(http.StatusConflict, "resource LedgerAccount is closed"),
		},
		"no idempotency key": {
			Method: http.MethodPost, Path: "/api/transactions/expenses",
			Body:       `{"idempotencyKey":"","balanceLedgerAccountId":100,"categoryId":200,"amount":"12.50","occurredAt":"2026-10-03T10:00:00Z"}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
		"balance 0": {
			Method: http.MethodPost, Path: "/api/transactions/expenses",
			Body:       `{"idempotencyKey":"9c1e","balanceLedgerAccountId":0,"categoryId":200,"amount":"12.50","occurredAt":"2026-10-03T10:00:00Z"}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
		"category 0": {
			Method: http.MethodPost, Path: "/api/transactions/expenses",
			Body:       `{"idempotencyKey":"9c1e","balanceLedgerAccountId":100,"categoryId":0,"amount":"12.50","occurredAt":"2026-10-03T10:00:00Z"}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
		"an amount that is not a decimal": {
			Method: http.MethodPost, Path: "/api/transactions/expenses",
			Body:       `{"idempotencyKey":"9c1e","balanceLedgerAccountId":100,"categoryId":200,"amount":"1,200","occurredAt":"2026-10-03T10:00:00Z"}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
		"no occurrence date": {
			Method: http.MethodPost, Path: "/api/transactions/expenses",
			Body:       `{"idempotencyKey":"9c1e","balanceLedgerAccountId":100,"categoryId":200,"amount":"12.50"}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
	})
}
