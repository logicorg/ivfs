package coowners

import (
	cot "github.com/logicorg/ivfs/finance/common/types/coownertypes"
	"github.com/logicorg/ivfs/internal/pkg/temporaltesting"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/stretchr/testify/require"
)

// Test_ListCoOwners checks that an account's co-owners are listed by name with
// their counterparty, that an account that is not joint has none, and that
// one that does not exist is not taken for one that is not joint.
func (s *UnitTestSuite) Test_ListCoOwners() {
	institution := &model.Institution{Name: "Revolut", Kind: "bank"}
	anna := &model.Counterparty{Name: "anna"}
	ben := &model.Counterparty{Name: "Ben"}
	temporaltesting.Insert(s.T(), s.DB, institution)
	temporaltesting.Insert(s.T(), s.DB, anna)
	temporaltesting.Insert(s.T(), s.DB, ben)
	counterparties := map[string]int64{"anna": anna.ID, "Ben": ben.ID}

	tests := []struct {
		name string
		// stored are the co-owners the account has before the list.
		stored []share
		// accountID is the account the params name, given the case's own.
		accountID func(account *model.FinancialAccount) int64
		want      []share
		wantErr   string
	}{
		{
			name:   "a joint account, listed by name whatever the case",
			stored: []share{{"Ben", "0.2"}, {"anna", "0.3"}},
			want:   []share{{"anna", "0.3"}, {"Ben", "0.2"}},
		},
		{
			name: "an account that is not joint",
			want: []share{},
		},
		{
			name:      "no account",
			accountID: func(*model.FinancialAccount) int64 { return 0 },
			wantErr:   "missing required parameters: FinancialAccountID",
		},
		{
			name:      "an account that does not exist",
			accountID: func(*model.FinancialAccount) int64 { return 999999 },
			wantErr:   "resource FinancialAccount not found with ID: 999999",
		},
	}

	for _, tt := range tests {
		account := &model.FinancialAccount{InstitutionID: institution.ID, Name: "Joint"}
		temporaltesting.Insert(s.T(), s.DB, account)
		var stored []model.FinancialAccountCoOwner
		for _, coOwner := range coOwnersOf(s, counterparties, tt.stored) {
			stored = append(stored, model.FinancialAccountCoOwner{FinancialAccountID: account.ID, CounterpartyID: coOwner.CounterpartyID, Share: coOwner.Share})
		}
		temporaltesting.InsertCoOwners(s.T(), s.DB, stored...)

		s.Run(tt.name, func() {
			params := cot.ListCoOwnersParams{FinancialAccountID: account.ID}
			if tt.accountID != nil {
				params.FinancialAccountID = tt.accountID(account)
			}

			activityResult, err := s.Env.ExecuteActivity(s.aa.ListCoOwners, params)

			if tt.wantErr != "" {
				require.ErrorContains(s.T(), err, tt.wantErr)
				return
			}
			require.NoError(s.T(), err)
			var result cot.ListCoOwnersResult
			require.NoError(s.T(), activityResult.Get(&result))
			require.NotNil(s.T(), result.CoOwners)
			require.Equal(s.T(), tt.want, sharesOf(s, result.CoOwners))
		})

		temporaltesting.DeleteIgnoreNotFound(s.T(), s.DB, (*model.FinancialAccount)(nil), account.ID)
	}
}
