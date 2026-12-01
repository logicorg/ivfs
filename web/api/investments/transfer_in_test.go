package investments

import (
	"net/http"
	"testing"
	"time"

	it "github.com/logicorg/ivfs/finance/common/types/investmenttypes"
	investmentswf "github.com/logicorg/ivfs/finance/workflows/facade/investments"
	"github.com/logicorg/ivfs/web/api/apitest"
	"github.com/shopspring/decimal"
	"go.temporal.io/sdk/temporal"
)

// TestTransferInAsset checks that the form is passed to RecordInvestment as a
// transfer in, with its decimals exact (900.00 arrives as 900) and its cost
// only when given, that a transfer in of unknown cost returns no entry, that
// a zero amount is an unknown one, that a refusal keeps its status, and that a form Huma rejects runs no workflow.
func TestTransferInAsset(t *testing.T) {
	const form = `{"idempotencyKey":"c3f9","financialAccountId":20,"assetId":7,"units":"10","occurredAt":"2026-01-01T00:00:00Z"`
	const cost = `,"amount":"900.00","currencyCode":"EUR","source":"opening"`
	unknown := it.TransferInInput{
		IdempotencyKey: "c3f9", FinancialAccountID: 20, AssetID: 7, Units: decimal.NewFromInt(10),
		OccurredAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	opening := unknown
	opening.Amount, opening.CurrencyCode, opening.Source = decimal.NewFromInt(900), "EUR", it.TransferInOpening
	contribution := opening
	contribution.Source = it.TransferInContribution
	contribution.Description, contribution.TagIDs = "from the old broker", []int64{3, 4}
	transferIn := func(params it.TransferInInput, result it.TradeResult, err error) *apitest.WorkflowCall {
		return &apitest.WorkflowCall{Workflow: investmentswf.RecordInvestment,
			Params: it.RecordInvestmentInput{Kind: it.KindTransferIn, TransferIn: &params}, Result: result, Err: err}
	}
	const noAmount = "tags need the amount the units cost: without it no journal entry is written to carry them"
	withTags := unknown
	withTags.TagIDs = []int64{3}
	const noBalance = `financial account 20 has no "Investments" balance to hold units: transfer them into a brokerage account`

	apitest.RunCases(t, Register, map[string]apitest.Case{
		"record a transfer in at its cost": {
			Method: http.MethodPost, Path: "/api/investments/transfers-in", Body: form + cost + `}`,
			Call:       transferIn(opening, it.TradeResult{JournalEntryID: 61, PositionMovementID: 62}, nil),
			WantStatus: http.StatusOK, WantBody: `{"journalEntryId":61,"positionMovementId":62}`,
		},
		"a contribution with a note and tags": {
			Method: http.MethodPost, Path: "/api/investments/transfers-in",
			Body:       form + `,"amount":"900.00","currencyCode":"EUR","source":"contribution","description":"from the old broker","tagIds":[3,4]}`,
			Call:       transferIn(contribution, it.TradeResult{JournalEntryID: 61, PositionMovementID: 62}, nil),
			WantStatus: http.StatusOK, WantBody: `{"journalEntryId":61,"positionMovementId":62}`,
		},
		"of an unknown cost": {
			Method: http.MethodPost, Path: "/api/investments/transfers-in", Body: form + `}`,
			Call:       transferIn(unknown, it.TradeResult{PositionMovementID: 62}, nil),
			WantStatus: http.StatusOK, WantBody: `{"positionMovementId":62}`,
		},
		"an amount of zero": {
			Method: http.MethodPost, Path: "/api/investments/transfers-in", Body: form + `,"amount":"0"}`,
			Call:       transferIn(unknown, it.TradeResult{PositionMovementID: 62}, nil),
			WantStatus: http.StatusOK, WantBody: `{"positionMovementId":62}`,
		},
		"tags without an amount": {
			Method: http.MethodPost, Path: "/api/investments/transfers-in", Body: form + `,"tagIds":[3]}`,
			Call:       transferIn(withTags, it.TradeResult{}, temporal.NewApplicationError(noAmount, "ErrInvalidParameter")),
			WantStatus: http.StatusUnprocessableEntity,
			WantBody:   apitest.Problem(http.StatusUnprocessableEntity, noAmount),
		},
		"an unknown asset": {
			Method: http.MethodPost, Path: "/api/investments/transfers-in", Body: form + `}`,
			Call:       transferIn(unknown, it.TradeResult{}, apitest.ChildWorkflowError("ErrNotFound", "resource Asset not found with ID: 7")),
			WantStatus: http.StatusNotFound,
			WantBody:   apitest.Problem(http.StatusNotFound, "resource Asset not found with ID: 7"),
		},
		"an empty source": {
			Method: http.MethodPost, Path: "/api/investments/transfers-in", Body: form + `,"source":""}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
		"an account without Investments": {
			Method: http.MethodPost, Path: "/api/investments/transfers-in", Body: form + `}`,
			Call:       transferIn(unknown, it.TradeResult{}, temporal.NewApplicationError(noBalance, "ErrInvalidParameter")),
			WantStatus: http.StatusUnprocessableEntity,
			WantBody:   apitest.Problem(http.StatusUnprocessableEntity, noBalance),
		},
		"a closed account": {
			Method: http.MethodPost, Path: "/api/investments/transfers-in", Body: form + cost + `}`,
			Call:       transferIn(opening, it.TradeResult{}, apitest.ChildWorkflowError("ErrResourceClosed", "resource FinancialAccount with ID: 20 is closed")),
			WantStatus: http.StatusConflict,
			WantBody:   apitest.Problem(http.StatusConflict, "resource FinancialAccount with ID: 20 is closed"),
		},
		"an unknown source": {
			Method: http.MethodPost, Path: "/api/investments/transfers-in",
			Body:       form + `,"amount":"900.00","currencyCode":"EUR","source":"gift"}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
		"no units": {
			Method: http.MethodPost, Path: "/api/investments/transfers-in",
			Body:       `{"idempotencyKey":"c3f9","financialAccountId":20,"assetId":7,"occurredAt":"2026-01-01T00:00:00Z"}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
		"an amount that is not a decimal": {
			Method: http.MethodPost, Path: "/api/investments/transfers-in", Body: form + `,"amount":"nine hundred"}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
	})
}
