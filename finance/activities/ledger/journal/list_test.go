package journal

import (
	"time"

	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	"github.com/logicorg/ivfs/internal/pkg/temporaltesting"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/model/testhelpers"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

var listDay = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

func listAt(day int) time.Time { return listDay.AddDate(0, 0, day) }

// journalFixture is the ledger the list tests read. It is only read, so the
// cases of a test share one.
type journalFixture struct {
	cash, groceries, salary, rent, tax *model.LedgerAccount
	tesco, employer                    *model.Counterparty
	// taxes is the category of the tax posting of entry 0 and food that of
	// the groceries posting of entry 1, the only postings with one. taxes is
	// under duties, and leisure has no posting.
	duties, taxes, food, leisure *model.Category
	// entries are in the order the list returns them, oldest first:
	//
	//	0  day 1  posted  salary: cash 80 and tax 20 against salary 100  (employer, payroll-1, "March pay")
	//	1  day 2  posted  groceries 20 against cash                      (tesco, tesco-1, "Weekly shop")
	//	2  day 3  posted  groceries 30 against cash                      (tesco, tesco-2, "50% off_sale")
	//	3  day 3  posted  rent 50 against cash                           (same instant as 2, "Rent")
	//	4  day 4  draft   groceries 5 against cash
	//	5  day 5  draft   rent 7 against cash
	entries []*model.JournalEntry
}

func (s *UnitTestSuite) seedJournal() journalFixture {
	s.T().Helper()

	eur := testhelpers.Euro()
	temporaltesting.Insert(s.T(), s.DB, eur)
	f := journalFixture{
		cash:      testLedgerAccount(s.T(), s.DB, eur.ID, "cash", model.LedgerAccountAsset),
		groceries: testLedgerAccount(s.T(), s.DB, eur.ID, "groceries", model.LedgerAccountExpense),
		salary:    testLedgerAccount(s.T(), s.DB, eur.ID, "salary", model.LedgerAccountIncome),
		rent:      testLedgerAccount(s.T(), s.DB, eur.ID, "rent", model.LedgerAccountExpense),
		tax:       testLedgerAccount(s.T(), s.DB, eur.ID, "tax", model.LedgerAccountExpense),
		tesco:     &model.Counterparty{Name: "Tesco"},
		employer:  &model.Counterparty{Name: "Employer"},
		duties:    &model.Category{Kind: model.LedgerAccountExpense, Name: "Duties"},
		food:      &model.Category{Kind: model.LedgerAccountExpense, Name: "Food"},
		leisure:   &model.Category{Kind: model.LedgerAccountExpense, Name: "Leisure"},
	}
	temporaltesting.Insert(s.T(), s.DB, f.tesco)
	temporaltesting.Insert(s.T(), s.DB, f.employer)
	for _, category := range []*model.Category{f.duties, f.food, f.leisure} {
		temporaltesting.Insert(s.T(), s.DB, category)
	}
	f.taxes = &model.Category{ParentID: &f.duties.ID, Kind: model.LedgerAccountExpense, Name: "Taxes"}
	temporaltesting.Insert(s.T(), s.DB, f.taxes)

	debit := func(account *model.LedgerAccount, amount int64) model.Posting {
		return model.Posting{LedgerAccountID: account.ID, Amount: decimal.NewFromInt(amount), Side: model.PostingDebit}
	}
	credit := func(account *model.LedgerAccount, amount int64) model.Posting {
		return model.Posting{LedgerAccountID: account.ID, Amount: decimal.NewFromInt(amount), Side: model.PostingCredit}
	}
	entry := func(day int, counterparty *model.Counterparty, externalID, description string) *model.JournalEntry {
		e := &model.JournalEntry{OccurredAt: listAt(day)}
		if description != "" {
			e.Description = ptr.NewPtr(description)
		}
		if counterparty != nil {
			e.CounterpartyID = &counterparty.ID
		}
		if externalID != "" {
			e.ExternalID = ptr.NewPtr(externalID)
		}
		return e
	}

	f.entries = []*model.JournalEntry{
		entry(1, f.employer, "payroll-1", "March pay"),
		entry(2, f.tesco, "tesco-1", "Weekly shop"),
		entry(3, f.tesco, "tesco-2", "50% off_sale"),
		entry(3, nil, "", "Rent"),
		entry(4, nil, "", ""),
		entry(5, nil, "", ""),
	}
	taxed := debit(f.tax, 20)
	taxed.CategoryID = &f.taxes.ID
	temporaltesting.InsertPostedJournalEntry(s.T(), s.DB, f.entries[0], debit(f.cash, 80), taxed, credit(f.salary, 100))
	eaten := debit(f.groceries, 20)
	eaten.CategoryID = &f.food.ID
	temporaltesting.InsertPostedJournalEntry(s.T(), s.DB, f.entries[1], eaten, credit(f.cash, 20))
	temporaltesting.InsertPostedJournalEntry(s.T(), s.DB, f.entries[2], debit(f.groceries, 30), credit(f.cash, 30))
	temporaltesting.InsertPostedJournalEntry(s.T(), s.DB, f.entries[3], debit(f.rent, 50), credit(f.cash, 50))
	s.insertDraft(f.entries[4], debit(f.groceries, 5), credit(f.cash, 5))
	s.insertDraft(f.entries[5], debit(f.rent, 7), credit(f.cash, 7))
	return f
}

// insertDraft inserts an entry with its postings, left as a draft.
func (s *UnitTestSuite) insertDraft(entry *model.JournalEntry, postings ...model.Posting) {
	s.T().Helper()

	entry.Status = model.JournalEntryDraft
	temporaltesting.Insert(s.T(), s.DB, entry)
	for n := range postings {
		postings[n].JournalEntryID, postings[n].LineNumber = entry.ID, n+1
	}
	_, err := s.DB.NewInsert().Model(&postings).Exec(s.T().Context())
	require.NoError(s.T(), err)
}

func (s *UnitTestSuite) listEntries(params jt.ListJournalEntriesParams) jt.ListJournalEntriesResult {
	s.T().Helper()

	activityResult, err := s.Env.ExecuteActivity(s.ja.ListJournalEntries, params)
	require.NoError(s.T(), err)
	var result jt.ListJournalEntriesResult
	require.NoError(s.T(), activityResult.Get(&result))
	return result
}

func entryIDs(entries []model.JournalEntry) []int64 {
	ids := make([]int64, len(entries))
	for n := range entries {
		ids[n] = entries[n].ID
	}
	return ids
}

// idsOf returns the ids of the entries at the given positions of the fixture.
func (f journalFixture) idsOf(positions ...int) []int64 {
	ids := make([]int64, len(positions))
	for n, position := range positions {
		ids[n] = f.entries[position].ID
	}
	return ids
}

// Test_ListJournalEntries checks each filter of the list, both directions, and
// that the filters combine.
func (s *UnitTestSuite) Test_ListJournalEntries() {
	f := s.seedJournal()

	tests := map[string]struct {
		params jt.ListJournalEntriesParams
		// want are the positions in the fixture of the entries listed, in order.
		want []int
	}{
		"everything, oldest first": {
			params: jt.ListJournalEntriesParams{},
			want:   []int{0, 1, 2, 3, 4, 5},
		},
		"everything, newest first": {
			params: jt.ListJournalEntriesParams{Descending: true},
			want:   []int{5, 4, 3, 2, 1, 0},
		},
		"a ledger account with several entries": {
			params: jt.ListJournalEntriesParams{LedgerAccountID: f.groceries.ID},
			want:   []int{1, 2, 4},
		},
		"a ledger account that every entry but one has": {
			params: jt.ListJournalEntriesParams{LedgerAccountID: f.cash.ID},
			want:   []int{0, 1, 2, 3, 4, 5},
		},
		"a ledger account of one posting in one entry": {
			params: jt.ListJournalEntriesParams{LedgerAccountID: f.tax.ID},
			want:   []int{0},
		},
		"a category": {
			params: jt.ListJournalEntriesParams{CategoryIDs: []int64{f.food.ID}},
			want:   []int{1},
		},
		"a category, by the one it is under": {
			params: jt.ListJournalEntriesParams{CategoryIDs: []int64{f.duties.ID}},
			want:   []int{0},
		},
		"several categories": {
			params: jt.ListJournalEntriesParams{CategoryIDs: []int64{f.food.ID, f.taxes.ID, f.leisure.ID}},
			want:   []int{0, 1},
		},
		"a category without postings": {
			params: jt.ListJournalEntriesParams{CategoryIDs: []int64{f.leisure.ID}},
			want:   []int{},
		},
		"a category and a counterparty together": {
			params: jt.ListJournalEntriesParams{CategoryIDs: []int64{f.duties.ID, f.food.ID}, CounterpartyID: f.tesco.ID},
			want:   []int{1},
		},
		"a counterparty": {
			params: jt.ListJournalEntriesParams{CounterpartyID: f.tesco.ID},
			want:   []int{1, 2},
		},
		"an external id": {
			params: jt.ListJournalEntriesParams{ExternalID: "tesco-2"},
			want:   []int{2},
		},
		"an external id that only starts the same": {
			params: jt.ListJournalEntriesParams{ExternalID: "tesco"},
			want:   []int{},
		},
		"posted entries": {
			params: jt.ListJournalEntriesParams{Statuses: []model.JournalEntryStatus{model.JournalEntryPosted}},
			want:   []int{0, 1, 2, 3},
		},
		"draft entries": {
			params: jt.ListJournalEntriesParams{Statuses: []model.JournalEntryStatus{model.JournalEntryDraft}},
			want:   []int{4, 5},
		},
		"several statuses": {
			params: jt.ListJournalEntriesParams{Statuses: []model.JournalEntryStatus{model.JournalEntryDraft, model.JournalEntryPosted}},
			want:   []int{0, 1, 2, 3, 4, 5},
		},
		"a range includes its start": {
			params: jt.ListJournalEntriesParams{From: listAt(3)},
			want:   []int{2, 3, 4, 5},
		},
		"a range excludes its end": {
			params: jt.ListJournalEntriesParams{To: listAt(3)},
			want:   []int{0, 1},
		},
		"a range between two dates": {
			params: jt.ListJournalEntriesParams{From: listAt(2), To: listAt(4)},
			want:   []int{1, 2, 3},
		},
		"a range after the entries": {
			params: jt.ListJournalEntriesParams{From: listAt(10)},
			want:   []int{},
		},
		"an account and a status together": {
			params: jt.ListJournalEntriesParams{LedgerAccountID: f.groceries.ID, Statuses: []model.JournalEntryStatus{model.JournalEntryPosted}},
			want:   []int{1, 2},
		},
		"an account, a counterparty and a range together": {
			params: jt.ListJournalEntriesParams{LedgerAccountID: f.cash.ID, CounterpartyID: f.tesco.ID, From: listAt(2), To: listAt(3)},
			want:   []int{1},
		},
		"filters that no entry satisfies together": {
			params: jt.ListJournalEntriesParams{LedgerAccountID: f.salary.ID, CounterpartyID: f.tesco.ID},
			want:   []int{},
		},
		"a search in descriptions, whatever the case": {
			params: jt.ListJournalEntriesParams{Query: "SHOP"},
			want:   []int{1},
		},
		"a search in counterparty names": {
			params: jt.ListJournalEntriesParams{Query: "tes"},
			want:   []int{1, 2},
		},
		"a search inside a counterparty name": {
			params: jt.ListJournalEntriesParams{Query: "ploy"},
			want:   []int{0},
		},
		"a search matching a description and a counterparty of different entries": {
			params: jt.ListJournalEntriesParams{Query: "e"},
			want:   []int{0, 1, 2, 3},
		},
		"a search for a percent sign matches only one": {
			params: jt.ListJournalEntriesParams{Query: "%"},
			want:   []int{2},
		},
		"a search for an underscore matches only one": {
			params: jt.ListJournalEntriesParams{Query: "_"},
			want:   []int{2},
		},
		"a search for a backslash": {
			params: jt.ListJournalEntriesParams{Query: `\`},
			want:   []int{},
		},
		"a search that matches nothing": {
			params: jt.ListJournalEntriesParams{Query: "holiday"},
			want:   []int{},
		},
		"a search and a counterparty together": {
			params: jt.ListJournalEntriesParams{Query: "sale", CounterpartyID: f.tesco.ID},
			want:   []int{2},
		},
		"a search and a range together": {
			params: jt.ListJournalEntriesParams{Query: "tesco", From: listAt(3)},
			want:   []int{2},
		},
		"a filtered list, newest first": {
			params: jt.ListJournalEntriesParams{LedgerAccountID: f.rent.ID, Descending: true},
			want:   []int{5, 3},
		},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			result := s.listEntries(tc.params)

			require.Equal(s.T(), f.idsOf(tc.want...), entryIDs(result.Entries))
			require.Nil(s.T(), result.Next)
		})
	}
}

// Test_ListJournalEntries_Postings checks that each entry comes back with its
// counterparty and all its postings, in line order, and with the ledger account
// of each and the category of the ones that carry one.
func (s *UnitTestSuite) Test_ListJournalEntries_Postings() {
	f := s.seedJournal()

	result := s.listEntries(jt.ListJournalEntriesParams{From: listAt(1), To: listAt(3)})

	require.Len(s.T(), result.Entries, 2)
	payroll, groceries := result.Entries[0], result.Entries[1]
	require.Equal(s.T(), f.entries[0].ID, payroll.ID)
	require.Len(s.T(), payroll.Postings, 3)
	for n, want := range []struct {
		account *model.LedgerAccount
		amount  int64
		side    model.PostingSide
		// category is nil for a posting without one.
		category *model.Category
	}{
		{f.cash, 80, model.PostingDebit, nil},
		{f.tax, 20, model.PostingDebit, f.taxes},
		{f.salary, 100, model.PostingCredit, nil},
	} {
		posting := payroll.Postings[n]
		require.Equal(s.T(), n+1, posting.LineNumber)
		require.Equal(s.T(), payroll.ID, posting.JournalEntryID)
		require.Equal(s.T(), want.account.ID, posting.LedgerAccountID)
		require.True(s.T(), decimal.NewFromInt(want.amount).Equal(posting.Amount))
		require.Equal(s.T(), want.side, posting.Side)
		require.NotNil(s.T(), posting.LedgerAccount)
		require.Equal(s.T(), want.account.Name, posting.LedgerAccount.Name)
		if want.category == nil {
			require.Nil(s.T(), posting.CategoryID)
			require.Nil(s.T(), posting.Category)
			continue
		}
		require.Equal(s.T(), want.category.ID, *posting.CategoryID)
		require.NotNil(s.T(), posting.Category)
		require.Equal(s.T(), want.category.Name, posting.Category.Name)
	}
	require.Equal(s.T(), f.employer.ID, *payroll.CounterpartyID)
	require.NotNil(s.T(), payroll.Counterparty)
	require.Equal(s.T(), f.employer.Name, payroll.Counterparty.Name)
	require.Equal(s.T(), "payroll-1", *payroll.ExternalID)
	require.Equal(s.T(), model.JournalEntryPosted, payroll.Status)

	require.Equal(s.T(), f.entries[1].ID, groceries.ID)
	require.Len(s.T(), groceries.Postings, 2, "the postings of one entry are not mixed with the next one's")
}

// Test_ListJournalEntries_Pages checks that following the cursor lists every
// entry once and in order, in either direction and whatever the page size,
// including when a page ends between two entries of the same instant.
func (s *UnitTestSuite) Test_ListJournalEntries_Pages() {
	f := s.seedJournal()

	tests := map[string]struct {
		params jt.ListJournalEntriesParams
		// pages are the positions in the fixture of the entries of each page.
		pages [][]int
	}{
		"an entry a page": {
			params: jt.ListJournalEntriesParams{Limit: 1},
			pages:  [][]int{{0}, {1}, {2}, {3}, {4}, {5}},
		},
		"a page ending inside an instant": {
			params: jt.ListJournalEntriesParams{Limit: 3},
			pages:  [][]int{{0, 1, 2}, {3, 4, 5}},
		},
		"a page that is exactly the rest": {
			params: jt.ListJournalEntriesParams{Limit: 4},
			pages:  [][]int{{0, 1, 2, 3}, {4, 5}},
		},
		"a page holding everything": {
			params: jt.ListJournalEntriesParams{Limit: 6},
			pages:  [][]int{{0, 1, 2, 3, 4, 5}},
		},
		"an entry a page, newest first": {
			params: jt.ListJournalEntriesParams{Limit: 1, Descending: true},
			pages:  [][]int{{5}, {4}, {3}, {2}, {1}, {0}},
		},
		"a page ending inside an instant, newest first": {
			params: jt.ListJournalEntriesParams{Limit: 3, Descending: true},
			pages:  [][]int{{5, 4, 3}, {2, 1, 0}},
		},
		"a filtered list": {
			params: jt.ListJournalEntriesParams{Limit: 2, LedgerAccountID: f.cash.ID, Statuses: []model.JournalEntryStatus{model.JournalEntryPosted}},
			pages:  [][]int{{0, 1}, {2, 3}},
		},
		"a search": {
			params: jt.ListJournalEntriesParams{Limit: 1, Query: "e", Descending: true},
			pages:  [][]int{{3}, {2}, {1}, {0}},
		},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			params := tc.params

			for n, want := range tc.pages {
				result := s.listEntries(params)

				require.Equal(s.T(), f.idsOf(want...), entryIDs(result.Entries), "page %d", n)
				if n == len(tc.pages)-1 {
					require.Nil(s.T(), result.Next, "the last page has no next")
					continue
				}
				require.NotNil(s.T(), result.Next, "page %d", n)
				last := result.Entries[len(result.Entries)-1]
				require.Equal(s.T(), last.ID, result.Next.ID)
				require.True(s.T(), last.OccurredAt.Equal(result.Next.OccurredAt))
				params.After = result.Next
			}
		})
	}
}

// Test_ListJournalEntries_Validation checks that parameters that cannot select a
// page are rejected.
func (s *UnitTestSuite) Test_ListJournalEntries_Validation() {
	_, err := s.Env.ExecuteActivity(s.ja.ListJournalEntries, jt.ListJournalEntriesParams{Limit: jt.MaxJournalEntriesLimit + 1})

	require.ErrorContains(s.T(), err, "limit")
}

// Test_ListJournalEntries_TiesAreOrderedById checks that entries of the same
// instant are listed by id, in either direction, and that pages can end between
// them. Two instants have two entries each, one stored in the order of its ids
// and the other against it, so that each direction meets a pair stored the wrong
// way round. The date index, which would return them by id anyway, is dropped so
// that only the query can order them.
func (s *UnitTestSuite) Test_ListJournalEntries_TiesAreOrderedById() {
	eur := testhelpers.Euro()
	temporaltesting.Insert(s.T(), s.DB, eur)
	cash := testLedgerAccount(s.T(), s.DB, eur.ID, "cash", model.LedgerAccountAsset)
	salary := testLedgerAccount(s.T(), s.DB, eur.ID, "salary", model.LedgerAccountIncome)
	_, err := s.DB.ExecContext(s.T().Context(), "DROP INDEX ledger.journal_entry_occurred_at_idx")
	require.NoError(s.T(), err)

	// The entries are inserted in this order, with the ids they are listed by.
	stored := []struct {
		id  int64
		day int
	}{{5001, 1}, {5002, 1}, {6002, 2}, {6001, 2}}
	for _, e := range stored {
		temporaltesting.InsertPostedJournalEntry(s.T(), s.DB, &model.JournalEntry{ID: e.id, OccurredAt: listAt(e.day)},
			model.Posting{LedgerAccountID: cash.ID, Amount: decimal.NewFromInt(1), Side: model.PostingDebit},
			model.Posting{LedgerAccountID: salary.ID, Amount: decimal.NewFromInt(1), Side: model.PostingCredit},
		)
	}
	oldestFirst := []int64{5001, 5002, 6001, 6002}
	newestFirst := []int64{6002, 6001, 5002, 5001}

	require.Equal(s.T(), oldestFirst, entryIDs(s.listEntries(jt.ListJournalEntriesParams{}).Entries))
	require.Equal(s.T(), newestFirst, entryIDs(s.listEntries(jt.ListJournalEntriesParams{Descending: true}).Entries))

	for _, descending := range []bool{false, true} {
		params := jt.ListJournalEntriesParams{Limit: 1, Descending: descending}
		var walked []int64
		for {
			page := s.listEntries(params)
			walked = append(walked, entryIDs(page.Entries)...)
			if page.Next == nil {
				break
			}
			params.After = page.Next
		}

		want := oldestFirst
		if descending {
			want = newestFirst
		}
		require.Equal(s.T(), want, walked, "walking the pages, newest first is %t", descending)
	}
}

// Test_ListJournalEntries_Tags checks that each entry comes with its own tags,
// by name, and an entry without any with none. The third entry, tagged too,
// is off the page.
func (s *UnitTestSuite) Test_ListJournalEntries_Tags() {
	f := s.seedJournal()
	vacation, reimbursable := &model.Tag{Name: "vacation"}, &model.Tag{Name: "Reimbursable"}
	temporaltesting.Insert(s.T(), s.DB, vacation)
	temporaltesting.Insert(s.T(), s.DB, reimbursable)
	links := []model.JournalEntryTag{
		{JournalEntryID: f.entries[0].ID, TagID: vacation.ID},
		{JournalEntryID: f.entries[0].ID, TagID: reimbursable.ID},
		{JournalEntryID: f.entries[2].ID, TagID: vacation.ID},
	}
	_, err := s.DB.NewInsert().Model(&links).Exec(s.T().Context())
	require.NoError(s.T(), err)

	result := s.listEntries(jt.ListJournalEntriesParams{From: listAt(1), To: listAt(3)})

	require.Len(s.T(), result.Entries, 2)
	names := func(entry model.JournalEntry) []string {
		out := []string{}
		for _, tag := range entry.Tags {
			out = append(out, tag.Name)
		}
		return out
	}
	require.Equal(s.T(), []string{"Reimbursable", "vacation"}, names(result.Entries[0]))
	require.Equal(s.T(), []string{}, names(result.Entries[1]), "the tags of an entry off the page are not mixed in")
}

// Test_ListJournalEntries_ByTags checks that the tag filter lists the entries
// with any of the tags named, each once however many of them it has.
func (s *UnitTestSuite) Test_ListJournalEntries_ByTags() {
	f := s.seedJournal()
	vacation, reimbursable, unused := &model.Tag{Name: "vacation"}, &model.Tag{Name: "Reimbursable"}, &model.Tag{Name: "unused"}
	for _, tag := range []*model.Tag{vacation, reimbursable, unused} {
		temporaltesting.Insert(s.T(), s.DB, tag)
	}
	links := []model.JournalEntryTag{
		{JournalEntryID: f.entries[0].ID, TagID: vacation.ID},
		{JournalEntryID: f.entries[0].ID, TagID: reimbursable.ID},
		{JournalEntryID: f.entries[2].ID, TagID: vacation.ID},
		{JournalEntryID: f.entries[4].ID, TagID: reimbursable.ID},
	}
	_, err := s.DB.NewInsert().Model(&links).Exec(s.T().Context())
	require.NoError(s.T(), err)

	tests := map[string]struct {
		params jt.ListJournalEntriesParams
		// want are the positions in the fixture of the entries listed, in order.
		want []int
	}{
		"a tag": {
			params: jt.ListJournalEntriesParams{TagIDs: []int64{vacation.ID}},
			want:   []int{0, 2},
		},
		"several tags, on one entry and on others": {
			params: jt.ListJournalEntriesParams{TagIDs: []int64{vacation.ID, reimbursable.ID}},
			want:   []int{0, 2, 4},
		},
		"a tag on no entry": {
			params: jt.ListJournalEntriesParams{TagIDs: []int64{unused.ID}},
			want:   []int{},
		},
		"a tag and a status together": {
			params: jt.ListJournalEntriesParams{TagIDs: []int64{reimbursable.ID}, Statuses: []model.JournalEntryStatus{model.JournalEntryDraft}},
			want:   []int{4},
		},
		"a tag, a page at a time": {
			params: jt.ListJournalEntriesParams{TagIDs: []int64{vacation.ID, reimbursable.ID}, Limit: 1, After: &jt.JournalEntryCursor{OccurredAt: f.entries[0].OccurredAt, ID: f.entries[0].ID}},
			want:   []int{2},
		},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			result := s.listEntries(tc.params)

			require.Equal(s.T(), f.idsOf(tc.want...), entryIDs(result.Entries))
		})
	}
}

// Test_ListJournalEntries_ByFlow checks the flow filter on an entry of each
// shape, and that it lists exactly the entries whose Flow is the one asked
// for, so a row never shows a flow its filter leaves out.
func (s *UnitTestSuite) Test_ListJournalEntries_ByFlow() {
	eur, usd := testhelpers.Euro(), testhelpers.USDollar()
	temporaltesting.Insert(s.T(), s.DB, eur)
	temporaltesting.Insert(s.T(), s.DB, usd)
	institution := &model.Institution{Name: "Bank", Kind: "bank"}
	temporaltesting.Insert(s.T(), s.DB, institution)
	bank := &model.FinancialAccount{InstitutionID: institution.ID, Name: "Bank account"}
	temporaltesting.Insert(s.T(), s.DB, bank)
	balance := func(currencyID int64, name string, kind model.LedgerAccountKind) *model.LedgerAccount {
		account := &model.LedgerAccount{FinancialAccountID: &bank.ID, CurrencyID: currencyID, Name: name, Kind: kind}
		temporaltesting.Insert(s.T(), s.DB, account)
		return account
	}
	var (
		cash        = balance(eur.ID, "Cash", model.LedgerAccountAsset)
		dollars     = balance(usd.ID, "Dollars", model.LedgerAccountAsset)
		card        = balance(eur.ID, "Card balance", model.LedgerAccountLiability)
		investments = balance(eur.ID, model.BrokerageInvestmentsBalance, model.LedgerAccountAsset)
		expenses    = testLedgerAccount(s.T(), s.DB, eur.ID, "Expenses", model.LedgerAccountExpense)
		income      = testLedgerAccount(s.T(), s.DB, eur.ID, "Income", model.LedgerAccountIncome)
		opening     = testLedgerAccount(s.T(), s.DB, eur.ID, "Opening balances", model.LedgerAccountEquity)
		clearingEUR = testLedgerAccount(s.T(), s.DB, eur.ID, "FX clearing", model.LedgerAccountAsset)
		clearingUSD = testLedgerAccount(s.T(), s.DB, usd.ID, "FX clearing", model.LedgerAccountAsset)
	)
	debit := func(account *model.LedgerAccount, amount int64) model.Posting {
		return model.Posting{LedgerAccountID: account.ID, Amount: decimal.NewFromInt(amount), Side: model.PostingDebit}
	}
	credit := func(account *model.LedgerAccount, amount int64) model.Posting {
		return model.Posting{LedgerAccountID: account.ID, Amount: decimal.NewFromInt(amount), Side: model.PostingCredit}
	}
	anna := &model.Counterparty{Name: "Anna"}
	temporaltesting.Insert(s.T(), s.DB, anna)
	temporaltesting.InsertCoOwners(s.T(), s.DB, model.FinancialAccountCoOwner{
		FinancialAccountID: bank.ID, CounterpartyID: anna.ID, Share: decimal.RequireFromString("0.5"),
	})
	share := &model.LedgerAccount{FinancialAccountID: &bank.ID, CurrencyID: eur.ID, Name: "Share: Anna", Kind: model.LedgerAccountLiability, CounterpartyID: &anna.ID}
	temporaltesting.Insert(s.T(), s.DB, share)
	groceries := &model.Category{Kind: model.LedgerAccountExpense, Name: "Groceries"}
	temporaltesting.Insert(s.T(), s.DB, groceries)
	salary := &model.Category{Kind: model.LedgerAccountIncome, Name: "Salary"}
	temporaltesting.Insert(s.T(), s.DB, salary)
	// part is a posting in category, as a split posts each part of a shared amount.
	part := func(posting model.Posting, category *model.Category) model.Posting {
		posting.CategoryID = &category.ID
		return posting
	}

	// shapes are posted one a day, in this order.
	shapes := []struct {
		name     string
		postings []model.Posting
		draft    bool
		want     model.JournalEntryFlow
	}{
		{name: "an expense", postings: []model.Posting{debit(expenses, 10), credit(cash, 10)}, want: model.JournalEntryFlowExpense},
		{name: "a split expense", postings: []model.Posting{debit(expenses, 20), debit(expenses, 10), credit(cash, 30)}, want: model.JournalEntryFlowExpense},
		{name: "a refund", postings: []model.Posting{debit(cash, 5), credit(expenses, 5)}, want: model.JournalEntryFlowExpense},
		{name: "a draft expense", postings: []model.Posting{debit(expenses, 3), credit(card, 3)}, draft: true, want: model.JournalEntryFlowExpense},
		{name: "an income", postings: []model.Posting{debit(cash, 100), credit(income, 100)}, want: model.JournalEntryFlowIncome},
		{name: "a transfer", postings: []model.Posting{debit(card, 50), credit(cash, 50)}, want: model.JournalEntryFlowTransfer},
		{name: "a transfer with a charge", postings: []model.Posting{debit(card, 50), debit(expenses, 2), credit(cash, 52)}, want: model.JournalEntryFlowTransfer},
		{name: "a transfer between currencies", postings: []model.Posting{
			debit(clearingEUR, 100), credit(cash, 100), debit(dollars, 110), credit(clearingUSD, 110),
		}, want: model.JournalEntryFlowTransfer},
		{name: "a payslip with tax withheld", postings: []model.Posting{debit(cash, 80), debit(expenses, 20), credit(income, 100)}},
		{name: "a trade", postings: []model.Posting{debit(investments, 100), credit(cash, 100)}},
		{name: "an opening balance", postings: []model.Posting{debit(cash, 10), credit(opening, 10)}},
		{name: "a shared expense", postings: []model.Posting{
			part(debit(expenses, 5), groceries), part(debit(share, 5), groceries), credit(cash, 10),
		}, want: model.JournalEntryFlowExpense},
		{name: "a shared income", postings: []model.Posting{
			debit(cash, 10), part(credit(income, 5), salary), part(credit(share, 5), salary),
		}, want: model.JournalEntryFlowIncome},
		{name: "a co-owner's withdrawal", postings: []model.Posting{debit(share, 8), credit(cash, 8)}, want: model.JournalEntryFlowExpense},
		{name: "a co-owner's deposit", postings: []model.Posting{debit(cash, 50), credit(share, 50)}, want: model.JournalEntryFlowIncome},
		{name: "a gift from a co-owner's share", postings: []model.Posting{part(debit(expenses, 4), groceries), credit(share, 4)}, want: model.JournalEntryFlowExpense},
		{name: "an opening balance of a joint account", postings: []model.Posting{debit(cash, 20), credit(share, 10), credit(opening, 10)}},
	}
	byFlow := map[model.JournalEntryFlow][]int64{}
	for day, shape := range shapes {
		entry := &model.JournalEntry{OccurredAt: listAt(day)}
		if shape.draft {
			s.insertDraft(entry, shape.postings...)
		} else {
			temporaltesting.InsertPostedJournalEntry(s.T(), s.DB, entry, shape.postings...)
		}
		byFlow[shape.want] = append(byFlow[shape.want], entry.ID)
	}

	everything := s.listEntries(jt.ListJournalEntriesParams{})
	require.Len(s.T(), everything.Entries, len(shapes))
	for n, entry := range everything.Entries {
		require.Equal(s.T(), shapes[n].want, entry.Flow(), shapes[n].name)
	}

	for _, flow := range []model.JournalEntryFlow{model.JournalEntryFlowExpense, model.JournalEntryFlowIncome, model.JournalEntryFlowTransfer} {
		s.Run(string(flow), func() {
			result := s.listEntries(jt.ListJournalEntriesParams{Flow: flow})

			require.Equal(s.T(), byFlow[flow], entryIDs(result.Entries))
			for _, entry := range result.Entries {
				require.Equal(s.T(), flow, entry.Flow(), "entry %d", entry.ID)
			}
		})
	}

	s.Run("a flow and a status together", func() {
		result := s.listEntries(jt.ListJournalEntriesParams{Flow: model.JournalEntryFlowExpense, Statuses: []model.JournalEntryStatus{model.JournalEntryDraft}})

		require.Equal(s.T(), byFlow[model.JournalEntryFlowExpense][3:4], entryIDs(result.Entries))
	})
}
