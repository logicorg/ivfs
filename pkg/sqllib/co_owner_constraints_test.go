package sqllib_test

import (
	"context"
	"strconv"
	"strings"

	"github.com/logicorg/ivfs/internal/pkg/temporaltesting"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/sqllib"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
)

// Test_CoOwners checks the rules of the co-owners of a joint account: each
// owns a share between 0 and 1, together they leave the person a share, and
// once written they are never changed, except by deleting the account. Each
// case starts from an account and two counterparties.
//
// The statements name their rows with :account, :anna, and :ben.
func (s *UnitTestSuite) Test_CoOwners() {
	tests := []struct {
		name       string
		statements []string
		wantErr    string
		// wantCoOwners is the number of co-owners left after the statements.
		wantCoOwners int
	}{
		{
			name: "two co-owners leave the person half",
			statements: []string{
				`INSERT INTO account.financial_account_co_owner (financial_account_id, counterparty_id, share) VALUES (:account, :anna, 0.3), (:account, :ben, 0.2)`,
			},
			wantCoOwners: 2,
		},
		{
			name: "a share of 0",
			statements: []string{
				`INSERT INTO account.financial_account_co_owner (financial_account_id, counterparty_id, share) VALUES (:account, :anna, 0)`,
			},
			wantErr: "financial_account_co_owner_share_check",
		},
		{
			name: "a share of 1 leaves the person nothing",
			statements: []string{
				`INSERT INTO account.financial_account_co_owner (financial_account_id, counterparty_id, share) VALUES (:account, :anna, 1)`,
			},
			wantErr: "together they must own less than 1",
		},
		{
			name: "shares inserted at once that add up to 1",
			statements: []string{
				`INSERT INTO account.financial_account_co_owner (financial_account_id, counterparty_id, share) VALUES (:account, :anna, 0.5), (:account, :ben, 0.5)`,
			},
			wantErr: "together they must own less than 1",
		},
		{
			name: "a share that takes the total past 1",
			statements: []string{
				`INSERT INTO account.financial_account_co_owner (financial_account_id, counterparty_id, share) VALUES (:account, :anna, 0.6)`,
				`INSERT INTO account.financial_account_co_owner (financial_account_id, counterparty_id, share) VALUES (:account, :ben, 0.4)`,
			},
			wantErr: "together they must own less than 1",
		},
		{
			name: "the same co-owner twice",
			statements: []string{
				`INSERT INTO account.financial_account_co_owner (financial_account_id, counterparty_id, share) VALUES (:account, :anna, 0.2), (:account, :anna, 0.2)`,
			},
			wantErr: "financial_account_co_owner_pkey",
		},
		{
			name: "a co-owner of an account that does not exist",
			statements: []string{
				`INSERT INTO account.financial_account_co_owner (financial_account_id, counterparty_id, share) VALUES (999999, :anna, 0.5)`,
			},
			wantErr: "financial_account_co_owner_financial_account_id_fkey",
		},
		{
			name: "changing a share",
			statements: []string{
				`INSERT INTO account.financial_account_co_owner (financial_account_id, counterparty_id, share) VALUES (:account, :anna, 0.5)`,
				`UPDATE account.financial_account_co_owner SET share = 0.4 WHERE financial_account_id = :account`,
			},
			wantErr: "cannot be changed",
		},
		{
			name: "removing a co-owner",
			statements: []string{
				`INSERT INTO account.financial_account_co_owner (financial_account_id, counterparty_id, share) VALUES (:account, :anna, 0.5)`,
				`DELETE FROM account.financial_account_co_owner WHERE financial_account_id = :account`,
			},
			wantErr: "cannot be changed",
		},
		{
			name: "deleting a counterparty that co-owns an account",
			statements: []string{
				`INSERT INTO account.financial_account_co_owner (financial_account_id, counterparty_id, share) VALUES (:account, :anna, 0.5)`,
				`DELETE FROM ledger.counterparty WHERE id = :anna`,
			},
			wantErr: "financial_account_co_owner_counterparty_id_fkey",
		},
		{
			name: "deleting the account deletes its co-owners",
			statements: []string{
				`INSERT INTO account.financial_account_co_owner (financial_account_id, counterparty_id, share) VALUES (:account, :anna, 0.3), (:account, :ben, 0.2)`,
				`DELETE FROM account.financial_account WHERE id = :account`,
			},
		},
	}

	for _, tt := range tests {
		institution := &model.Institution{Name: "Revolut", Kind: "bank"}
		temporaltesting.Insert(s.T(), s.DB, institution)
		account := &model.FinancialAccount{InstitutionID: institution.ID, Name: "Joint"}
		anna := &model.Counterparty{Name: "Anna"}
		ben := &model.Counterparty{Name: "Ben"}
		temporaltesting.Insert(s.T(), s.DB, account)
		temporaltesting.Insert(s.T(), s.DB, anna)
		temporaltesting.Insert(s.T(), s.DB, ben)

		s.Run(tt.name, func() {
			names := strings.NewReplacer(
				":account", strconv.FormatInt(account.ID, 10),
				":anna", strconv.FormatInt(anna.ID, 10),
				":ben", strconv.FormatInt(ben.ID, 10),
			)
			err := s.DB.RunInTx(s.T().Context(), nil, func(ctx context.Context, tx bun.Tx) error {
				for _, statement := range tt.statements {
					if _, err := tx.ExecContext(ctx, names.Replace(statement)); err != nil {
						return err
					}
				}
				return nil
			})
			if tt.wantErr != "" {
				require.ErrorContains(s.T(), err, tt.wantErr)
				return
			}
			require.NoError(s.T(), err)
			require.Equal(s.T(), tt.wantCoOwners, s.Count[model.FinancialAccountCoOwner]())
		})

		temporaltesting.DeleteIgnoreNotFound(s.T(), s.DB, (*model.FinancialAccount)(nil), account.ID)
		temporaltesting.DeleteIgnoreNotFound(s.T(), s.DB, (*model.Counterparty)(nil), anna.ID)
		temporaltesting.DeleteIgnoreNotFound(s.T(), s.DB, (*model.Counterparty)(nil), ben.ID)
		temporaltesting.DeleteIgnoreNotFound(s.T(), s.DB, (*model.Institution)(nil), institution.ID)
	}
}

// Test_ShareBalances checks that a ledger account names a counterparty only as
// the share balance of a co-owner of its own account: a liability, one per
// co-owner and currency. Each case starts from a joint account, of which Anna
// is a co-owner and Ben is not, and from a currency.
//
// The statements name their rows with :account, :anna, :ben, and :eur.
func (s *UnitTestSuite) Test_ShareBalances() {
	tests := []struct {
		name       string
		statements []string
		wantErr    string
		// wantShareBalances is the number of share balances left afterwards.
		wantShareBalances int
	}{
		{
			name: "a co-owner's share balance",
			statements: []string{
				`INSERT INTO ledger.ledger_account (financial_account_id, currency_id, name, kind, counterparty_id) VALUES (:account, :eur, 'Share: Anna', 'liability', :anna)`,
			},
			wantShareBalances: 1,
		},
		{
			name: "renaming the co-owner keeps the share balance theirs",
			statements: []string{
				`INSERT INTO ledger.ledger_account (financial_account_id, currency_id, name, kind, counterparty_id) VALUES (:account, :eur, 'Share: Anna', 'liability', :anna)`,
				`UPDATE ledger.counterparty SET name = 'Annie' WHERE id = :anna`,
			},
			wantShareBalances: 1,
		},
		{
			name: "a share balance of a counterparty that is not a co-owner",
			statements: []string{
				`INSERT INTO ledger.ledger_account (financial_account_id, currency_id, name, kind, counterparty_id) VALUES (:account, :eur, 'Share: Ben', 'liability', :ben)`,
			},
			wantErr: "ledger_account_co_owner_fkey",
		},
		{
			name: "a second share balance of a co-owner in a currency",
			statements: []string{
				`INSERT INTO ledger.ledger_account (financial_account_id, currency_id, name, kind, counterparty_id) VALUES (:account, :eur, 'Share: Anna', 'liability', :anna)`,
				`INSERT INTO ledger.ledger_account (financial_account_id, currency_id, name, kind, counterparty_id) VALUES (:account, :eur, 'Anna''s share', 'liability', :anna)`,
			},
			wantErr: "ledger_account_share_balance_key",
		},
		{
			name: "an asset as a share balance",
			statements: []string{
				`INSERT INTO ledger.ledger_account (financial_account_id, currency_id, name, kind, counterparty_id) VALUES (:account, :eur, 'Share: Anna', 'asset', :anna)`,
			},
			wantErr: "ledger_account_share_balance_check",
		},
		{
			name: "a shared account as a share balance",
			statements: []string{
				`INSERT INTO ledger.ledger_account (currency_id, name, kind, counterparty_id) VALUES (:eur, 'Share: Anna', 'liability', :anna)`,
			},
			wantErr: "ledger_account_share_balance_check",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			institution := &model.Institution{Name: "Revolut", Kind: "bank"}
			temporaltesting.Insert(s.T(), s.DB, institution)
			account := &model.FinancialAccount{InstitutionID: institution.ID, Name: "Joint"}
			anna := &model.Counterparty{Name: "Anna"}
			ben := &model.Counterparty{Name: "Ben"}
			eur := &model.Currency{Code: "EUR", Name: "Euro", Precision: 2}
			temporaltesting.Insert(s.T(), s.DB, account)
			temporaltesting.Insert(s.T(), s.DB, anna)
			temporaltesting.Insert(s.T(), s.DB, ben)
			temporaltesting.Insert(s.T(), s.DB, eur)
			temporaltesting.InsertCoOwners(s.T(), s.DB, model.FinancialAccountCoOwner{FinancialAccountID: account.ID, CounterpartyID: anna.ID, Share: decimal.RequireFromString("0.5")})
			defer func() {
				// The share balances first: they hold the co-owner, which the
				// financial account's deletion would cascade to.
				_, err := s.DB.NewDelete().Model((*model.LedgerAccount)(nil)).Where("currency_id = ?", eur.ID).Exec(s.T().Context())
				require.NoError(s.T(), err)
				temporaltesting.DeleteIgnoreNotFound(s.T(), s.DB, (*model.FinancialAccount)(nil), account.ID)
				temporaltesting.DeleteIgnoreNotFound(s.T(), s.DB, (*model.Counterparty)(nil), anna.ID)
				temporaltesting.DeleteIgnoreNotFound(s.T(), s.DB, (*model.Counterparty)(nil), ben.ID)
				temporaltesting.DeleteIgnoreNotFound(s.T(), s.DB, (*model.Currency)(nil), eur.ID)
				temporaltesting.DeleteIgnoreNotFound(s.T(), s.DB, (*model.Institution)(nil), institution.ID)
			}()

			names := strings.NewReplacer(
				":account", strconv.FormatInt(account.ID, 10),
				":anna", strconv.FormatInt(anna.ID, 10),
				":ben", strconv.FormatInt(ben.ID, 10),
				":eur", strconv.FormatInt(eur.ID, 10),
			)
			err := s.DB.RunInTx(s.T().Context(), nil, func(ctx context.Context, tx bun.Tx) error {
				for _, statement := range tt.statements {
					if _, err := tx.ExecContext(ctx, names.Replace(statement)); err != nil {
						return err
					}
				}
				return nil
			})
			if tt.wantErr != "" {
				require.ErrorContains(s.T(), err, tt.wantErr)
				return
			}
			require.NoError(s.T(), err)
			require.Equal(s.T(), tt.wantShareBalances, s.CountWhere[model.LedgerAccount]("counterparty_id = ?", anna.ID))
		})
	}
}

// Test_ShareBalancesOnAnOlderDatabase checks that a database bootstrapped
// before joint accounts, whose ledger accounts have no counterparty, gets the
// column and the share balance rules on the next start.
func (s *UnitTestSuite) Test_ShareBalancesOnAnOlderDatabase() {
	ctx := s.T().Context()
	_, err := s.DB.ExecContext(ctx, `ALTER TABLE ledger.ledger_account DROP COLUMN counterparty_id CASCADE`)
	require.NoError(s.T(), err)

	require.NoError(s.T(), sqllib.InitDatabase(ctx, s.DB))

	var names []string
	err = s.DB.NewRaw(`SELECT conname FROM pg_constraint WHERE conrelid = 'ledger.ledger_account'::regclass AND conname IN ('ledger_account_share_balance_check', 'ledger_account_co_owner_fkey') ORDER BY conname`).Scan(ctx, &names)
	require.NoError(s.T(), err)
	require.Equal(s.T(), []string{"ledger_account_co_owner_fkey", "ledger_account_share_balance_check"}, names)
}
