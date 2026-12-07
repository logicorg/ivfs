package journal

import (
	"context"
	"fmt"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	cot "github.com/logicorg/ivfs/finance/common/types/coownertypes"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	coownerswf "github.com/logicorg/ivfs/finance/workflows/ledger/coowners"
	journalwf "github.com/logicorg/ivfs/finance/workflows/ledger/journal"
	"github.com/logicorg/ivfs/web/api/gateway"
	"go.temporal.io/sdk/client"
)

func registerRetrieve(api huma.API, c client.Client) {
	huma.Register(api, huma.Operation{
		OperationID: "get-journal-entry",
		Method:      http.MethodGet,
		Path:        "/api/journal-entries/{id}",
		Summary:     "Get a journal entry with its postings and counterparty",
		Tags:        tags,
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, in *RetrieveJournalEntryInput) (*RetrieveJournalEntryOutput, error) {
		result, err := gateway.RunWorkflow[jt.RetrieveJournalEntryResult](ctx, c, journalwf.RetrieveJournalEntry,
			jt.RetrieveJournalEntryParams{ID: in.ID})
		if err != nil {
			return nil, err
		}
		if result.JournalEntry == nil {
			return nil, gateway.WorkflowError(fmt.Errorf("journal entry %d was retrieved empty", in.ID))
		}
		entry, err := newEntry(result.JournalEntry)
		if err != nil {
			return nil, gateway.WorkflowError(err)
		}

		joint, err := isJoint(ctx, c, soleBalanceOf(result.JournalEntry))
		if err != nil {
			return nil, err
		}

		return &RetrieveJournalEntryOutput{Body: EntryDetail{
			Entry: entry, PostedAt: result.JournalEntry.PostedAt, CreatedAt: result.JournalEntry.CreatedAt,
			Transaction: transactionOf(result.JournalEntry, joint),
		}}, nil
	})
}

// isJoint reports whether the balance, a ledger account id, belongs to a joint
// account: one with co-owners, whose share balances are listed for it. 0, for
// an entry that does not need to know, asks nothing.
func isJoint(ctx context.Context, c client.Client, balanceID int64) (bool, error) {
	if balanceID == 0 {
		return false, nil
	}
	listed, err := gateway.RunWorkflow[cot.ListShareBalancesResult](ctx, c, coownerswf.ListShareBalances,
		cot.ListShareBalancesParams{BalanceLedgerAccountID: balanceID})
	if err != nil {
		return false, err
	}
	return len(listed.ShareBalances) > 0, nil
}
