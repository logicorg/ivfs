package coowners

import (
	cot "github.com/logicorg/ivfs/finance/common/types/coownertypes"
	"github.com/logicorg/ivfs/internal/pkg/temporaltesting"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/stretchr/testify/require"
)

// Test_ListShareBalances checks that an amount on a joint account's balance is
// split onto its co-owners' share balances in its currency, ordered by name,
// and that nothing is split for an account that is not joint or for a share
// balance itself. Each case starts from an account in EUR with a "Cash"
// balance, of which Ben and anna own the given shares.
func (s *UnitTestSuite) Test_ListShareBalances() {
	tests := []struct {
		name string
		// coOwners are the shares of the account, none when it is not joint.
		coOwners []share
		// withShareBalances names the co-owners given a share balance in EUR.
		withShareBalances []string
		// balance is the ledger account the params name: "Cash", "Share: <name>",
		// "none" for no id, or "unknown" for one that does not exist.
		balance string
		// want is the shares of the share balances listed, by co-owner.
		want      []share
		wantErr   string
		precision int32
	}{
		{
			name:              "a balance of a joint account",
			coOwners:          []share{{"Ben", "0.2"}, {"anna", "0.3"}},
			withShareBalances: []string{"Ben", "anna"},
			balance:           "Cash",
			want:              []share{{"anna", "0.3"}, {"Ben", "0.2"}},
			precision:         2,
		},
		{
			name:      "a balance of an account that is not joint",
			balance:   "Cash",
			want:      []share{},
			precision: 2,
		},
		{
			name:              "a share balance, which is never split",
			coOwners:          []share{{"anna", "0.5"}},
			withShareBalances: []string{"anna"},
			balance:           "Share: anna",
			want:              []share{},
			precision:         2,
		},
		{
			name:              "a co-owner with no share balance in the currency",
			coOwners:          []share{{"Ben", "0.2"}, {"anna", "0.3"}},
			withShareBalances: []string{"anna"},
			balance:           "Cash",
			wantErr:           "co-owner Ben has no share balance",
		},
		{
			name:    "no balance",
			balance: "none",
			wantErr: "missing required parameters: BalanceLedgerAccountID",
		},
		{
			name:    "a balance that does not exist",
			balance: "unknown",
			wantErr: "resource LedgerAccount not found with ID: 999999",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			institution := &model.Institution{Name: "Revolut", Kind: "bank"}
			anna := &model.Counterparty{Name: "anna"}
			ben := &model.Counterparty{Name: "Ben"}
			eur := &model.Currency{Code: "EUR", Name: "Euro", Precision: 2}
			temporaltesting.Insert(s.T(), s.DB, institution)
			temporaltesting.Insert(s.T(), s.DB, anna)
			temporaltesting.Insert(s.T(), s.DB, ben)
			temporaltesting.Insert(s.T(), s.DB, eur)
			account := &model.FinancialAccount{InstitutionID: institution.ID, Name: "Joint"}
			temporaltesting.Insert(s.T(), s.DB, account)
			counterparties := map[string]int64{"anna": anna.ID, "Ben": ben.ID}
			defer func() {
				_, err := s.DB.NewDelete().Model((*model.LedgerAccount)(nil)).Where("currency_id = ?", eur.ID).Exec(s.T().Context())
				require.NoError(s.T(), err)
				temporaltesting.DeleteIgnoreNotFound(s.T(), s.DB, (*model.FinancialAccount)(nil), account.ID)
				temporaltesting.DeleteIgnoreNotFound(s.T(), s.DB, (*model.Counterparty)(nil), anna.ID)
				temporaltesting.DeleteIgnoreNotFound(s.T(), s.DB, (*model.Counterparty)(nil), ben.ID)
				temporaltesting.DeleteIgnoreNotFound(s.T(), s.DB, (*model.Currency)(nil), eur.ID)
				temporaltesting.DeleteIgnoreNotFound(s.T(), s.DB, (*model.Institution)(nil), institution.ID)
			}()

			var stored []model.FinancialAccountCoOwner
			for _, coOwner := range coOwnersOf(s, counterparties, tt.coOwners) {
				stored = append(stored, model.FinancialAccountCoOwner{FinancialAccountID: account.ID, CounterpartyID: coOwner.CounterpartyID, Share: coOwner.Share})
			}
			temporaltesting.InsertCoOwners(s.T(), s.DB, stored...)

			ids := map[string]int64{"none": 0, "unknown": 999999}
			cash := &model.LedgerAccount{FinancialAccountID: &account.ID, CurrencyID: eur.ID, Name: "Cash", Kind: model.LedgerAccountAsset}
			temporaltesting.Insert(s.T(), s.DB, cash)
			ids["Cash"] = cash.ID
			// names maps each share balance back to its co-owner.
			names := map[int64]string{}
			for _, who := range tt.withShareBalances {
				shareBalance := &model.LedgerAccount{
					FinancialAccountID: &account.ID, CurrencyID: eur.ID, Name: "Share: " + who,
					Kind: model.LedgerAccountLiability, CounterpartyID: new(counterparties[who]),
				}
				temporaltesting.Insert(s.T(), s.DB, shareBalance)
				ids[shareBalance.Name] = shareBalance.ID
				names[shareBalance.ID] = who
			}

			activityResult, err := s.Env.ExecuteActivity(s.aa.ListShareBalances, cot.ListShareBalancesParams{BalanceLedgerAccountID: ids[tt.balance]})

			if tt.wantErr != "" {
				require.ErrorContains(s.T(), err, tt.wantErr)
				return
			}
			require.NoError(s.T(), err)
			var result cot.ListShareBalancesResult
			require.NoError(s.T(), activityResult.Get(&result))
			require.Equal(s.T(), tt.precision, result.Precision)
			got := make([]share, len(result.ShareBalances))
			for i, shareBalance := range result.ShareBalances {
				who := names[shareBalance.LedgerAccountID]
				require.Equal(s.T(), counterparties[who], shareBalance.CounterpartyID, "the co-owner of %s's share balance", who)
				got[i] = share{who: who, ratio: shareBalance.Share.String()}
			}
			require.Equal(s.T(), tt.want, got)
		})
	}
}
