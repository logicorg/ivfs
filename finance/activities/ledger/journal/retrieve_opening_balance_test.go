package journal

import (
	"testing"

	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	"github.com/logicorg/ivfs/internal/pkg/temporaltesting"
	"github.com/logicorg/ivfs/pkg/model/testhelpers"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

// Test_RetrieveOpeningBalance checks that the opening entry is returned with
// its amount in the balance's natural direction, and that a balance without
// one, or a ledger account that does not exist, is not found.
func (s *UnitTestSuite) Test_RetrieveOpeningBalance() {
	euro := testhelpers.Euro()
	temporaltesting.Insert(s.T(), s.DB, euro)

	tests := map[string]struct {
		setup      func(t *testing.T, f *openingFixture) (ledgerAccountID int64, entryID int64)
		wantAmount int64
		wantError  string
	}{
		"an asset": {
			setup: func(t *testing.T, f *openingFixture) (int64, int64) {
				return f.cash.ID, f.postOpening(s, t, f.cash, 100, openingDay)
			},
			wantAmount: 100,
		},
		"a negative asset": {
			setup: func(t *testing.T, f *openingFixture) (int64, int64) {
				return f.cash.ID, f.postOpening(s, t, f.cash, -30, openingDay)
			},
			wantAmount: -30,
		},
		"a liability": {
			setup: func(t *testing.T, f *openingFixture) (int64, int64) {
				return f.card.ID, f.postOpening(s, t, f.card, 250, openingDay)
			},
			wantAmount: 250,
		},
		"a balance without one": {
			setup:     func(t *testing.T, f *openingFixture) (int64, int64) { return f.cash.ID, 0 },
			wantError: "OpeningBalance",
		},
		"a ledger account that does not exist": {
			setup:     func(t *testing.T, f *openingFixture) (int64, int64) { return 999999, 0 },
			wantError: "LedgerAccount",
		},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			t := s.T()
			f := s.newOpeningFixture(t, euro.ID)
			defer f.delete(s, t)
			id, entryID := tc.setup(t, f)

			activityResult, err := s.Env.ExecuteActivity(s.ja.RetrieveOpeningBalance, jt.RetrieveOpeningBalanceParams{LedgerAccountID: id})
			if tc.wantError != "" {
				require.ErrorContains(t, err, tc.wantError)
				return
			}
			require.NoError(t, err)
			var result jt.RetrieveOpeningBalanceResult
			require.NoError(t, activityResult.Get(&result))
			require.Equal(t, entryID, result.JournalEntryID)
			require.True(t, decimal.NewFromInt(tc.wantAmount).Equal(result.Amount), "amount %s", result.Amount)
			require.True(t, openingDay.Equal(result.At))
		})
	}
}
