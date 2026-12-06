package journal

import (
	"time"

	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	"github.com/logicorg/ivfs/internal/pkg/temporaltesting"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/model/testhelpers"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func (s *UnitTestSuite) TestRetrieveJournalEntryWithRelationships() {
	euro := testhelpers.Euro()
	temporaltesting.Insert(s.T(), s.DB, euro)

	debit := testLedgerAccount(s.T(), s.DB, euro.ID, "cash", model.LedgerAccountAsset)
	credit := testLedgerAccount(s.T(), s.DB, euro.ID, "expense", model.LedgerAccountExpense)

	refunds := &model.Category{Kind: model.LedgerAccountExpense, Name: "Refunds"}
	temporaltesting.Insert(s.T(), s.DB, refunds)
	vacation, reimbursable := &model.Tag{Name: "vacation"}, &model.Tag{Name: "Reimbursable"}
	temporaltesting.Insert(s.T(), s.DB, vacation)
	temporaltesting.Insert(s.T(), s.DB, reimbursable)
	counterparty := &model.Counterparty{Name: "Coffee Shop"}
	temporaltesting.Insert(s.T(), s.DB, counterparty)

	entry := &model.JournalEntry{OccurredAt: time.Now().UTC(), CounterpartyID: &counterparty.ID}
	temporaltesting.InsertPostedJournalEntry(s.T(), s.DB, entry,
		model.Posting{LedgerAccountID: debit.ID, Amount: decimal.NewFromInt(12), Side: model.PostingDebit},
		model.Posting{LedgerAccountID: credit.ID, Amount: decimal.NewFromInt(12), Side: model.PostingCredit, CategoryID: &refunds.ID},
	)
	links := []model.JournalEntryTag{
		{JournalEntryID: entry.ID, TagID: vacation.ID},
		{JournalEntryID: entry.ID, TagID: reimbursable.ID},
	}
	_, err := s.DB.NewInsert().Model(&links).Exec(s.T().Context())
	require.NoError(s.T(), err)

	activityResult, err := s.Env.ExecuteActivity(s.ja.RetrieveJournalEntry, jt.RetrieveJournalEntryParams{ID: entry.ID})
	require.NoError(s.T(), err)
	var result jt.RetrieveJournalEntryResult
	require.NoError(s.T(), activityResult.Get(&result))
	require.Equal(s.T(), entry.ID, result.JournalEntry.ID)
	require.Equal(s.T(), model.JournalEntryPosted, result.JournalEntry.Status)
	require.Len(s.T(), result.JournalEntry.Postings, 2)

	uncategorized, categorized := result.JournalEntry.Postings[0], result.JournalEntry.Postings[1]
	require.Nil(s.T(), uncategorized.CategoryID)
	require.Nil(s.T(), uncategorized.Category, "a posting without a category loads none")
	require.Equal(s.T(), refunds.ID, *categorized.CategoryID)
	require.NotNil(s.T(), categorized.Category)
	require.Equal(s.T(), "Refunds", categorized.Category.Name)

	require.Len(s.T(), result.JournalEntry.Tags, 2)
	require.Equal(s.T(), "Reimbursable", result.JournalEntry.Tags[0].Name, "tags are ordered by name whatever the casing")
	require.Equal(s.T(), vacation.ID, result.JournalEntry.Tags[1].ID)

	require.NotNil(s.T(), result.JournalEntry.Counterparty)
	require.Equal(s.T(), counterparty.ID, result.JournalEntry.Counterparty.ID)
	require.Equal(s.T(), "Coffee Shop", result.JournalEntry.Counterparty.Name)
}
