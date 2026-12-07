package coowners

import (
	"time"

	cot "github.com/logicorg/ivfs/finance/common/types/coownertypes"
	"github.com/logicorg/ivfs/internal/pkg/temporaltesting"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/stretchr/testify/require"
)

// Test_CreateCoOwners checks that a new account takes co-owners who leave the
// person a share, and that a ratio that would not, or an account that cannot
// become joint, is refused before anything is written.
func (s *UnitTestSuite) Test_CreateCoOwners() {
	institution := &model.Institution{Name: "Revolut", Kind: "bank"}
	eur := &model.Currency{Code: "EUR", Name: "Euro", Precision: 2}
	anna := &model.Counterparty{Name: "Anna"}
	ben := &model.Counterparty{Name: "Ben"}
	temporaltesting.Insert(s.T(), s.DB, institution)
	temporaltesting.Insert(s.T(), s.DB, eur)
	temporaltesting.Insert(s.T(), s.DB, anna)
	temporaltesting.Insert(s.T(), s.DB, ben)
	counterparties := map[string]int64{"Anna": anna.ID, "Ben": ben.ID}

	tests := []struct {
		name string
		// accountID is the account the input names, given the case's own.
		accountID func(account *model.FinancialAccount) int64
		// closed closes the case's account before the create.
		closed bool
		// withBalance gives the case's account a balance before the create.
		withBalance bool
		coOwners    []share
		want        []share
		wantErr     string
	}{
		{
			name:     "two co-owners, listed by name",
			coOwners: []share{{"Ben", "0.2"}, {"Anna", "0.3"}},
			want:     []share{{"Anna", "0.3"}, {"Ben", "0.2"}},
		},
		{
			name:     "a share with 18 decimals",
			coOwners: []share{{"Anna", "0.333333333333333333"}},
			want:     []share{{"Anna", "0.333333333333333333"}},
		},
		{
			name:      "no account",
			accountID: func(*model.FinancialAccount) int64 { return 0 },
			coOwners:  []share{{"Anna", "0.5"}},
			wantErr:   "missing required parameters: FinancialAccountID",
		},
		{
			name:    "no co-owners",
			wantErr: "missing required parameters: CoOwners",
		},
		{
			name:     "a share of 0",
			coOwners: []share{{"Anna", "0"}},
			wantErr:  "share 0 of counterparty",
		},
		{
			name:     "a negative share",
			coOwners: []share{{"Anna", "-0.1"}},
			wantErr:  "must be above 0 and below 1",
		},
		{
			name:     "a share of 1",
			coOwners: []share{{"Anna", "1"}},
			wantErr:  "must be above 0 and below 1",
		},
		{
			name:     "a share with more decimals than are kept",
			coOwners: []share{{"Anna", "0.9999999999999999999"}},
			wantErr:  "has more than 18 decimals",
		},
		{
			name:     "shares that leave the person nothing",
			coOwners: []share{{"Anna", "0.5"}, {"Ben", "0.5"}},
			wantErr:  "co-owners own 1 of the account together",
		},
		{
			name:     "the same co-owner twice",
			coOwners: []share{{"Anna", "0.2"}, {"Anna", "0.2"}},
			wantErr:  "is a co-owner twice",
		},
		{
			name:      "an account that does not exist",
			accountID: func(*model.FinancialAccount) int64 { return 999999 },
			coOwners:  []share{{"Anna", "0.5"}},
			wantErr:   "resource FinancialAccount not found with ID: 999999",
		},
		{
			name:     "a closed account",
			closed:   true,
			coOwners: []share{{"Anna", "0.5"}},
			wantErr:  "is closed",
		},
		{
			name:        "an account that already has a balance",
			withBalance: true,
			coOwners:    []share{{"Anna", "0.5"}},
			wantErr:     "already has balances and cannot become joint",
		},
		{
			name:     "a counterparty that does not exist",
			coOwners: []share{{"Anna", "0.2"}, {"Carla", "0.2"}},
			wantErr:  "resource Counterparty not found with ID: 999999",
		},
	}

	for _, tt := range tests {
		account := &model.FinancialAccount{InstitutionID: institution.ID, Name: "Joint"}
		if tt.closed {
			closedAt := time.Now().UTC()
			account.ClosedAt = &closedAt
		}
		temporaltesting.Insert(s.T(), s.DB, account)
		balance := &model.LedgerAccount{FinancialAccountID: &account.ID, CurrencyID: eur.ID, Name: "Cash", Kind: model.LedgerAccountAsset}
		if tt.withBalance {
			temporaltesting.Insert(s.T(), s.DB, balance)
		}

		s.Run(tt.name, func() {
			input := cot.CreateCoOwnersInput{FinancialAccountID: account.ID, CoOwners: coOwnersOf(s, counterparties, tt.coOwners)}
			if tt.accountID != nil {
				input.FinancialAccountID = tt.accountID(account)
			}

			activityResult, err := s.Env.ExecuteActivity(s.aa.CreateCoOwners, input)

			if tt.wantErr != "" {
				require.ErrorContains(s.T(), err, tt.wantErr)
				require.Zero(s.T(), s.Count[model.FinancialAccountCoOwner]())
				return
			}
			require.NoError(s.T(), err)
			var result cot.CreateCoOwnersResult
			require.NoError(s.T(), activityResult.Get(&result))
			require.Equal(s.T(), tt.want, sharesOf(s, result.CoOwners))
			require.Equal(s.T(), len(tt.want), s.CountWhere[model.FinancialAccountCoOwner]("financial_account_id = ?", account.ID))
		})

		temporaltesting.DeleteIgnoreNotFound(s.T(), s.DB, (*model.LedgerAccount)(nil), balance.ID)
		temporaltesting.DeleteIgnoreNotFound(s.T(), s.DB, (*model.FinancialAccount)(nil), account.ID)
	}
}

// Test_CreateCoOwners_Idempotent checks that an account with co-owners keeps
// them: a retry returns them, and a create with another ratio returns them
// too and changes nothing, even once the account has balances.
func (s *UnitTestSuite) Test_CreateCoOwners_Idempotent() {
	institution := &model.Institution{Name: "Revolut", Kind: "bank"}
	eur := &model.Currency{Code: "EUR", Name: "Euro", Precision: 2}
	anna := &model.Counterparty{Name: "Anna"}
	ben := &model.Counterparty{Name: "Ben"}
	temporaltesting.Insert(s.T(), s.DB, institution)
	temporaltesting.Insert(s.T(), s.DB, eur)
	temporaltesting.Insert(s.T(), s.DB, anna)
	temporaltesting.Insert(s.T(), s.DB, ben)
	counterparties := map[string]int64{"Anna": anna.ID, "Ben": ben.ID}
	account := &model.FinancialAccount{InstitutionID: institution.ID, Name: "Joint"}
	temporaltesting.Insert(s.T(), s.DB, account)

	create := func(shares []share) []share {
		s.T().Helper()
		activityResult, err := s.Env.ExecuteActivity(s.aa.CreateCoOwners, cot.CreateCoOwnersInput{
			FinancialAccountID: account.ID,
			CoOwners:           coOwnersOf(s, counterparties, shares),
		})
		require.NoError(s.T(), err)
		var result cot.CreateCoOwnersResult
		require.NoError(s.T(), activityResult.Get(&result))
		return sharesOf(s, result.CoOwners)
	}

	want := []share{{"Anna", "0.5"}}
	require.Equal(s.T(), want, create([]share{{"Anna", "0.5"}}))
	temporaltesting.Insert(s.T(), s.DB, &model.LedgerAccount{FinancialAccountID: &account.ID, CurrencyID: eur.ID, Name: "Cash", Kind: model.LedgerAccountAsset})
	require.Equal(s.T(), want, create([]share{{"Anna", "0.5"}}))
	require.Equal(s.T(), want, create([]share{{"Anna", "0.3"}, {"Ben", "0.3"}}))

	var stored []model.FinancialAccountCoOwner
	require.NoError(s.T(), s.DB.NewSelect().Model(&stored).Relation("Counterparty").Scan(s.T().Context()))
	require.Equal(s.T(), want, sharesOf(s, stored))
}
