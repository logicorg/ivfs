package journal

import (
	"testing"
	"time"

	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	"github.com/logicorg/ivfs/internal/pkg/temporaltesting"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/model/testhelpers"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

var (
	openingDay = time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	laterDay   = time.Date(2026, 2, 1, 9, 0, 0, 0, time.UTC)
)

// openingFixture is a financial account with an asset and a liability
// balance, an "Investments" balance, the shared "Opening balances" account of
// their currency, and an expense account other entries book against.
type openingFixture struct {
	institution *model.Institution
	account     *model.FinancialAccount
	cash        *model.LedgerAccount
	card        *model.LedgerAccount
	investments *model.LedgerAccount
	other       *model.LedgerAccount
	opening     *model.LedgerAccount
	expenses    *model.LedgerAccount
	// extra are balances a case adds, deleted with the rest.
	extra   []*model.LedgerAccount
	entries []int64
}

func (s *UnitTestSuite) newOpeningFixture(t *testing.T, currencyID int64) *openingFixture {
	t.Helper()
	f := &openingFixture{
		institution: &model.Institution{Name: "Bank", Kind: "bank"},
	}
	temporaltesting.Insert(t, s.DB, f.institution)
	f.account = &model.FinancialAccount{InstitutionID: f.institution.ID, Name: "Current account"}
	temporaltesting.Insert(t, s.DB, f.account)

	balance := func(name string, kind model.LedgerAccountKind) *model.LedgerAccount {
		account := &model.LedgerAccount{FinancialAccountID: &f.account.ID, CurrencyID: currencyID, Name: name, Kind: kind}
		temporaltesting.Insert(t, s.DB, account)
		return account
	}
	f.cash = balance("Cash", model.LedgerAccountAsset)
	f.card = balance("Card balance", model.LedgerAccountLiability)
	f.investments = balance(model.BrokerageInvestmentsBalance, model.LedgerAccountAsset)
	f.other = balance("Savings", model.LedgerAccountAsset)
	f.opening = testLedgerAccount(t, s.DB, currencyID, "Opening balances", model.LedgerAccountEquity)
	f.expenses = testLedgerAccount(t, s.DB, currencyID, "Expenses", model.LedgerAccountExpense)
	return f
}

// post books a spend of 5 from the balance on a date.
func (f *openingFixture) post(s *UnitTestSuite, t *testing.T, balance *model.LedgerAccount, at time.Time) {
	t.Helper()
	entry := &model.JournalEntry{OccurredAt: at}
	temporaltesting.InsertPostedJournalEntry(t, s.DB, entry,
		model.Posting{LedgerAccountID: balance.ID, Amount: decimal.NewFromInt(5), Side: model.PostingCredit},
		model.Posting{LedgerAccountID: f.expenses.ID, Amount: decimal.NewFromInt(5), Side: model.PostingDebit},
	)
	f.entries = append(f.entries, entry.ID)
}

// postOpening books an opening entry on the balance, as OpenAccount did
// before this activity existed.
func (f *openingFixture) postOpening(s *UnitTestSuite, t *testing.T, balance *model.LedgerAccount, amount int64, at time.Time) int64 {
	t.Helper()
	postings := jt.OpeningBalancePostings(balance.ID, balance.Kind, f.opening.ID, decimal.NewFromInt(amount))
	entry := &model.JournalEntry{OccurredAt: at, IdempotencyKey: ptr.NewPtr(jt.OpeningBalanceKey(balance.ID)), Description: ptr.NewPtr("Opening balance")}
	temporaltesting.InsertPostedJournalEntry(t, s.DB, entry,
		model.Posting{LedgerAccountID: postings[0].LedgerAccountID, Amount: postings[0].Amount, Side: postings[0].Side},
		model.Posting{LedgerAccountID: postings[1].LedgerAccountID, Amount: postings[1].Amount, Side: postings[1].Side},
	)
	f.entries = append(f.entries, entry.ID)
	return entry.ID
}

func (f *openingFixture) delete(s *UnitTestSuite, t *testing.T) {
	t.Helper()
	_, err := s.DB.NewDelete().Model((*model.JournalEntryTag)(nil)).Where("true").Exec(t.Context())
	require.NoError(t, err)
	var keyed []int64
	require.NoError(t, s.DB.NewSelect().Model((*model.JournalEntry)(nil)).Column("id").
		Where("idempotency_key LIKE 'opening-balance:%'").Scan(t.Context(), &keyed))
	for _, id := range append(f.entries, keyed...) {
		temporaltesting.DeleteJournalEntry(t, s.DB, id)
	}
	for _, account := range append(f.extra, f.cash, f.card, f.investments, f.other, f.opening, f.expenses) {
		temporaltesting.Delete(t, s.DB, (*model.LedgerAccount)(nil), account.ID)
	}
	temporaltesting.Delete(t, s.DB, (*model.FinancialAccount)(nil), f.account.ID)
	temporaltesting.Delete(t, s.DB, (*model.Institution)(nil), f.institution.ID)
}

// Test_SetOpeningBalance checks every way an opening balance is set, changed,
// removed, or refused, and that each case run twice leaves what one run does.
func (s *UnitTestSuite) Test_SetOpeningBalance() {
	euro := testhelpers.Euro()
	temporaltesting.Insert(s.T(), s.DB, euro)
	dollar := testhelpers.USDollar()
	temporaltesting.Insert(s.T(), s.DB, dollar)

	type want struct {
		// none is no opening entry afterwards.
		none bool
		// sameEntry is the entry the case set up, kept in place.
		sameEntry bool
		amount    int64
		at        time.Time
		side      model.PostingSide
	}
	tests := map[string]struct {
		// setup returns the input's balance and, when the balance has one, its
		// opening entry.
		setup     func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64)
		input     func(f *openingFixture, balance *model.LedgerAccount) jt.SetOpeningBalanceInput
		want      want
		wantError string
	}{
		"set one on a balance with none": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) { return f.cash, 0 },
			want:  want{amount: 100, at: openingDay, side: model.PostingDebit},
		},
		"set one before the earliest posting": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) {
				f.post(s, t, f.cash, laterDay)
				return f.cash, 0
			},
			want: want{amount: 100, at: openingDay, side: model.PostingDebit},
		},
		"an earlier time on the day of the earliest posting": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) {
				f.post(s, t, f.cash, openingDay.Add(time.Hour))
				return f.cash, 0
			},
			want: want{amount: 100, at: openingDay, side: model.PostingDebit},
		},
		"a date equal to the earliest posting": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) {
				f.post(s, t, f.cash, openingDay)
				return f.cash, 0
			},
			wantError: "must be dated before 2026-01-01 09:00:00 UTC",
		},
		"a date after the earliest posting": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) {
				f.post(s, t, f.cash, openingDay.Add(-time.Hour))
				return f.cash, 0
			},
			wantError: "must be dated before 2026-01-01 08:00:00 UTC",
		},
		"postings on another balance do not count": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) {
				f.post(s, t, f.other, openingDay.Add(-time.Hour))
				return f.cash, 0
			},
			want: want{amount: 100, at: openingDay, side: model.PostingDebit},
		},
		"change the amount and date of an existing one": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) {
				return f.cash, f.postOpening(s, t, f.cash, 40, laterDay)
			},
			want: want{sameEntry: true, amount: 100, at: openingDay, side: model.PostingDebit},
		},
		"change only the amount, with later postings": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) {
				id := f.postOpening(s, t, f.cash, 40, openingDay)
				f.post(s, t, f.cash, laterDay)
				return f.cash, id
			},
			want: want{sameEntry: true, amount: 100, at: openingDay, side: model.PostingDebit},
		},
		"move an existing one past a posting": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) {
				id := f.postOpening(s, t, f.cash, 40, openingDay.Add(-48*time.Hour))
				f.post(s, t, f.cash, openingDay.Add(-24*time.Hour))
				return f.cash, id
			},
			wantError: "must be dated before 2025-12-31 09:00:00 UTC",
		},
		"zero removes an existing one": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) {
				return f.cash, f.postOpening(s, t, f.cash, 40, openingDay)
			},
			input: func(f *openingFixture, balance *model.LedgerAccount) jt.SetOpeningBalanceInput {
				return jt.SetOpeningBalanceInput{LedgerAccountID: balance.ID, At: openingDay}
			},
			want: want{none: true},
		},
		"zero with none changes nothing": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) { return f.cash, 0 },
			input: func(f *openingFixture, balance *model.LedgerAccount) jt.SetOpeningBalanceInput {
				return jt.SetOpeningBalanceInput{LedgerAccountID: balance.ID, At: openingDay}
			},
			want: want{none: true},
		},
		"a liability credits the balance": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) { return f.card, 0 },
			want:  want{amount: 100, at: openingDay, side: model.PostingCredit},
		},
		"a negative amount swaps the sides": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) { return f.cash, 0 },
			input: func(f *openingFixture, balance *model.LedgerAccount) jt.SetOpeningBalanceInput {
				return jt.SetOpeningBalanceInput{LedgerAccountID: balance.ID, Amount: decimal.NewFromInt(-100), At: openingDay}
			},
			want: want{amount: -100, at: openingDay, side: model.PostingCredit},
		},
		"if absent, with none": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) { return f.cash, 0 },
			input: func(f *openingFixture, balance *model.LedgerAccount) jt.SetOpeningBalanceInput {
				return jt.SetOpeningBalanceInput{LedgerAccountID: balance.ID, Amount: decimal.NewFromInt(100), At: openingDay, IfAbsent: true}
			},
			want: want{amount: 100, at: openingDay, side: model.PostingDebit},
		},
		"if absent, with the same amount": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) {
				return f.cash, f.postOpening(s, t, f.cash, 100, laterDay)
			},
			input: func(f *openingFixture, balance *model.LedgerAccount) jt.SetOpeningBalanceInput {
				return jt.SetOpeningBalanceInput{LedgerAccountID: balance.ID, Amount: decimal.NewFromInt(100), At: openingDay, IfAbsent: true}
			},
			want: want{sameEntry: true, amount: 100, at: laterDay, side: model.PostingDebit},
		},
		"if absent, with a different amount": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) {
				return f.cash, f.postOpening(s, t, f.cash, 40, laterDay)
			},
			input: func(f *openingFixture, balance *model.LedgerAccount) jt.SetOpeningBalanceInput {
				return jt.SetOpeningBalanceInput{LedgerAccountID: balance.ID, Amount: decimal.NewFromInt(100), At: openingDay, IfAbsent: true}
			},
			wantError: `balance "Cash" already has an opening balance of 40`,
		},
		"if absent, zero leaves an existing one": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) {
				return f.cash, f.postOpening(s, t, f.cash, 40, laterDay)
			},
			input: func(f *openingFixture, balance *model.LedgerAccount) jt.SetOpeningBalanceInput {
				return jt.SetOpeningBalanceInput{LedgerAccountID: balance.ID, At: openingDay, IfAbsent: true}
			},
			want: want{sameEntry: true, amount: 40, at: laterDay, side: model.PostingDebit},
		},
		"Investments is refused": {
			setup:     func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) { return f.investments, 0 },
			wantError: "holdings open through trades",
		},
		"a shared account is refused": {
			setup:     func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) { return f.opening, 0 },
			wantError: "only an asset or liability of a financial account can",
		},
		"an expense account is refused": {
			setup:     func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) { return f.expenses, 0 },
			wantError: "only an asset or liability of a financial account can",
		},
		"a currency with no Opening balances account": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) {
				dollars := &model.LedgerAccount{FinancialAccountID: &f.account.ID, CurrencyID: dollar.ID, Name: "Cash", Kind: model.LedgerAccountAsset}
				temporaltesting.Insert(t, s.DB, dollars)
				f.extra = append(f.extra, dollars)
				return dollars, 0
			},
			wantError: `has no shared "Opening balances" account in its currency`,
		},
		"a ledger account that does not exist": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) {
				return &model.LedgerAccount{ID: 999999}, 0
			},
			wantError: "not found",
		},
		"a closed balance": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) {
				s.close(f.cash)
				return f.cash, 0
			},
			wantError: "LedgerAccount",
		},
		"a closed financial account": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) {
				s.close(f.account)
				return f.cash, 0
			},
			wantError: "FinancialAccount",
		},
		"a closed institution": {
			setup: func(t *testing.T, f *openingFixture) (*model.LedgerAccount, int64) {
				s.close(f.institution)
				return f.cash, 0
			},
			wantError: "Institution",
		},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			t := s.T()
			f := s.newOpeningFixture(t, euro.ID)
			defer f.delete(s, t)

			balance, setUp := tc.setup(t, f)
			input := jt.SetOpeningBalanceInput{LedgerAccountID: balance.ID, Amount: decimal.NewFromInt(100), At: openingDay}
			if tc.input != nil {
				input = tc.input(f, balance)
			}

			// A second run is a retry: it must leave what the first did.
			var ids []*int64
			for range 2 {
				activityResult, err := s.Env.ExecuteActivity(s.ja.SetOpeningBalance, input)
				if tc.wantError != "" {
					require.ErrorContains(t, err, tc.wantError)
					if setUp != 0 {
						stored := s.storedEntry(setUp)
						require.Len(t, stored.Postings, 2)
					}
					return
				}
				require.NoError(t, err)
				var result jt.SetOpeningBalanceResult
				require.NoError(t, activityResult.Get(&result))
				ids = append(ids, result.JournalEntryID)
			}
			require.Equal(t, ids[0], ids[1])

			keyed := temporaltesting.CountWhere[model.JournalEntry](t, s.DB, "idempotency_key = ?", jt.OpeningBalanceKey(balance.ID))
			if tc.want.none {
				require.Nil(t, ids[0])
				require.Zero(t, keyed)
				return
			}
			require.Equal(t, 1, keyed)
			require.NotNil(t, ids[0])
			if tc.want.sameEntry {
				require.Equal(t, setUp, *ids[0])
			}

			stored := s.storedEntry(*ids[0])
			require.True(t, tc.want.at.Equal(stored.OccurredAt), "occurred at %s", stored.OccurredAt)
			require.Equal(t, ptr.NewPtr(jt.OpeningBalanceDescription), stored.Description)
			require.Len(t, stored.Postings, 2)
			amount := decimal.NewFromInt(tc.want.amount).Abs()
			for _, p := range stored.Postings {
				require.True(t, amount.Equal(p.Amount), "posting amount %s", p.Amount)
				switch p.LedgerAccountID {
				case balance.ID:
					require.Equal(t, tc.want.side, p.Side)
				case f.opening.ID:
					require.NotEqual(t, tc.want.side, p.Side)
				default:
					t.Fatalf("posting on unexpected ledger account %d", p.LedgerAccountID)
				}
			}
		})
	}
}

// Test_SetOpeningBalance_KeepsTags checks that changing an opening entry
// keeps the description and tags the person put on it, and that removing it
// still works.
func (s *UnitTestSuite) Test_SetOpeningBalance_KeepsTags() {
	euro := testhelpers.Euro()
	temporaltesting.Insert(s.T(), s.DB, euro)
	f := s.newOpeningFixture(s.T(), euro.ID)
	defer f.delete(s, s.T())
	id := f.postOpening(s, s.T(), f.cash, 40, openingDay)
	tag := &model.Tag{Name: "setup"}
	temporaltesting.Insert(s.T(), s.DB, tag)
	defer temporaltesting.Delete(s.T(), s.DB, (*model.Tag)(nil), tag.ID)
	_, err := s.DB.NewInsert().Model(&model.JournalEntryTag{JournalEntryID: id, TagID: tag.ID}).Exec(s.T().Context())
	require.NoError(s.T(), err)
	_, err = s.DB.NewUpdate().Model((*model.JournalEntry)(nil)).Set("description = ?", "Balance carried over").Where("id = ?", id).Exec(s.T().Context())
	require.NoError(s.T(), err)

	_, err = s.Env.ExecuteActivity(s.ja.SetOpeningBalance, jt.SetOpeningBalanceInput{
		LedgerAccountID: f.cash.ID, Amount: decimal.NewFromInt(100), At: openingDay,
	})
	require.NoError(s.T(), err)
	require.Equal(s.T(), 1, temporaltesting.CountWhere[model.JournalEntryTag](s.T(), s.DB, "journal_entry_id = ? AND tag_id = ?", id, tag.ID))
	require.Equal(s.T(), ptr.NewPtr("Balance carried over"), s.storedEntry(id).Description)

	// Removing it takes the tag link with it, and leaves the tag.
	_, err = s.Env.ExecuteActivity(s.ja.SetOpeningBalance, jt.SetOpeningBalanceInput{
		LedgerAccountID: f.cash.ID, At: openingDay,
	})
	require.NoError(s.T(), err)
	require.Zero(s.T(), temporaltesting.CountWhere[model.JournalEntry](s.T(), s.DB, "id = ?", id))
	require.Zero(s.T(), temporaltesting.CountWhere[model.JournalEntryTag](s.T(), s.DB, "journal_entry_id = ?", id))
}

// Test_SetOpeningBalance_Joint checks that a joint account's opening balance
// books each co-owner's part on their share balance, rounded half-even with
// the remainder left to the person, that a change splits it again, and that a
// share balance's own opening balance is not split.
func (s *UnitTestSuite) Test_SetOpeningBalance_Joint() {
	euro := testhelpers.Euro()
	temporaltesting.Insert(s.T(), s.DB, euro)

	type coOwner struct {
		name  string
		share string
	}
	tests := map[string]struct {
		coOwners []coOwner
		// withoutShareBalance is a co-owner whose share balance is missing.
		withoutShareBalance string
		// renameTo is the first co-owner's name after their share balance is
		// created, unchanged if empty.
		renameTo string
		balance  string
		// before is an opening balance set first, none if empty.
		before string
		amount string
		// want is each posting's amount by ledger account, debits positive;
		// nil is no opening entry.
		want      map[string]string
		wantError string
	}{
		"cash, half of it Anna's": {
			coOwners: []coOwner{{"Anna", "0.5"}},
			balance:  "Cash", amount: "1000",
			want: map[string]string{"Cash": "1000", "Share: Anna": "-500", "Opening balances": "-500"},
		},
		"a card's debt, owed partly by two co-owners": {
			coOwners: []coOwner{{"Anna", "0.3"}, {"Ben", "0.2"}},
			balance:  "Card balance", amount: "300",
			want: map[string]string{"Card balance": "-300", "Share: Anna": "90", "Share: Ben": "60", "Opening balances": "150"},
		},
		"an overdraft": {
			coOwners: []coOwner{{"Anna", "0.5"}},
			balance:  "Cash", amount: "-100",
			want: map[string]string{"Cash": "-100", "Share: Anna": "50", "Opening balances": "50"},
		},
		"a third, the remainder left to the person": {
			coOwners: []coOwner{{"Anna", "0.333333333333333333"}},
			balance:  "Cash", amount: "100",
			want: map[string]string{"Cash": "100", "Share: Anna": "-33.33", "Opening balances": "-66.67"},
		},
		"a part that rounds to nothing": {
			coOwners: []coOwner{{"Anna", "0.5"}},
			balance:  "Cash", amount: "0.01",
			want: map[string]string{"Cash": "0.01", "Opening balances": "-0.01"},
		},
		"parts that leave the person nothing": {
			coOwners: []coOwner{{"Anna", "0.9"}},
			balance:  "Cash", amount: "0.01",
			want: map[string]string{"Cash": "0.01", "Share: Anna": "-0.01"},
		},
		"a change, split again": {
			coOwners: []coOwner{{"Anna", "0.5"}},
			balance:  "Cash", before: "1000", amount: "600",
			want: map[string]string{"Cash": "600", "Share: Anna": "-300", "Opening balances": "-300"},
		},
		"a share balance, which is not split": {
			coOwners: []coOwner{{"Anna", "0.5"}},
			balance:  "Share: Anna", amount: "200",
			want: map[string]string{"Share: Anna": "-200", "Opening balances": "200"},
		},
		"a co-owner renamed since their share balance was created": {
			coOwners: []coOwner{{"Anna", "0.5"}}, renameTo: "Annie",
			balance: "Cash", amount: "1000",
			want: map[string]string{"Cash": "1000", "Share: Anna": "-500", "Opening balances": "-500"},
		},
		"three co-owners, whose rounded parts fit in the amount": {
			coOwners: []coOwner{{"Anna", "0.33"}, {"Ben", "0.33"}, {"Cleo", "0.33"}},
			balance:  "Cash", amount: "0.02",
			want: map[string]string{"Cash": "0.02", "Share: Anna": "-0.01", "Share: Cleo": "-0.01"},
		},
		"clearing, with a co-owner missing a share balance": {
			coOwners:            []coOwner{{"Anna", "0.5"}},
			withoutShareBalance: "Anna",
			balance:             "Cash", amount: "0",
		},
		"a co-owner without a share balance in the currency": {
			coOwners:            []coOwner{{"Anna", "0.3"}, {"Ben", "0.2"}},
			withoutShareBalance: "Ben",
			balance:             "Cash", amount: "100",
			wantError: `co-owner Ben has no share balance`,
		},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			t := s.T()
			f := s.newOpeningFixture(t, euro.ID)
			accounts := map[string]*model.LedgerAccount{"Cash": f.cash, "Card balance": f.card, "Opening balances": f.opening}
			var counterparties []*model.Counterparty
			for _, c := range tc.coOwners {
				counterparty := &model.Counterparty{Name: c.name}
				temporaltesting.Insert(t, s.DB, counterparty)
				counterparties = append(counterparties, counterparty)
				temporaltesting.InsertCoOwners(t, s.DB, model.FinancialAccountCoOwner{
					FinancialAccountID: f.account.ID, CounterpartyID: counterparty.ID, Share: decimal.RequireFromString(c.share),
				})
				if c.name == tc.withoutShareBalance {
					continue
				}
				share := &model.LedgerAccount{FinancialAccountID: &f.account.ID, CurrencyID: euro.ID, Name: "Share: " + c.name, Kind: model.LedgerAccountLiability, CounterpartyID: &counterparty.ID}
				temporaltesting.Insert(t, s.DB, share)
				f.extra = append(f.extra, share)
				accounts[share.Name] = share
			}
			defer func() {
				f.delete(s, t)
				for _, counterparty := range counterparties {
					temporaltesting.Delete(t, s.DB, (*model.Counterparty)(nil), counterparty.ID)
				}
			}()
			if tc.renameTo != "" {
				_, err := s.DB.NewUpdate().Model((*model.Counterparty)(nil)).Set("name = ?", tc.renameTo).Where("id = ?", counterparties[0].ID).Exec(t.Context())
				require.NoError(t, err)
			}
			balance := accounts[tc.balance]
			set := func(amount string) (*jt.SetOpeningBalanceResult, error) {
				activityResult, err := s.Env.ExecuteActivity(s.ja.SetOpeningBalance, jt.SetOpeningBalanceInput{
					LedgerAccountID: balance.ID, Amount: decimal.RequireFromString(amount), At: openingDay,
				})
				if err != nil {
					return nil, err
				}
				var result jt.SetOpeningBalanceResult
				require.NoError(t, activityResult.Get(&result))
				return &result, nil
			}
			if tc.before != "" {
				_, err := set(tc.before)
				require.NoError(t, err)
			}

			// Twice, which must leave what once does.
			var ids []int64
			for range 2 {
				result, err := set(tc.amount)
				if tc.wantError != "" {
					require.ErrorContains(t, err, tc.wantError)
					require.Zero(t, temporaltesting.CountWhere[model.JournalEntry](t, s.DB, "idempotency_key = ?", jt.OpeningBalanceKey(balance.ID)))
					return
				}
				require.NoError(t, err)
				if tc.want == nil {
					require.Nil(t, result.JournalEntryID)
					require.Zero(t, temporaltesting.CountWhere[model.JournalEntry](t, s.DB, "idempotency_key = ?", jt.OpeningBalanceKey(balance.ID)))
					continue
				}
				ids = append(ids, *result.JournalEntryID)
			}
			if tc.want == nil {
				return
			}
			require.Equal(t, ids[0], ids[1])

			names := make(map[int64]string, len(accounts))
			for name, account := range accounts {
				names[account.ID] = name
			}
			got := make(map[string]string)
			for _, p := range s.storedEntry(ids[0]).Postings {
				amount := p.Amount
				if p.Side == model.PostingCredit {
					amount = amount.Neg()
				}
				got[names[p.LedgerAccountID]] = amount.String()
			}
			require.Equal(t, tc.want, got)
		})
	}
}
