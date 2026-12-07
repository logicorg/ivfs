package sqllib

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"
)

// ensureCoOwnerConstraints keeps the co-owners of a joint account to a ratio
// that leaves the person a share, and fixes it once written: entries are split
// when they are posted, so a ratio that changed afterwards would no longer
// match them. It also ties each share balance to a co-owner of its account.
// It is safe to call repeatedly.
func ensureCoOwnerConstraints(ctx context.Context, db *bun.DB) error {
	if _, err := db.ExecContext(ctx,
		`ALTER TABLE account.financial_account_co_owner ADD CONSTRAINT financial_account_co_owner_share_check CHECK (share > 0 AND share < 1)`,
	); err != nil && !isDuplicateConstraintError(err) {
		return fmt.Errorf("install co-owner constraint: %w", err)
	}

	// Locking the account before adding up its shares serialises two
	// transactions adding co-owners to it, which would otherwise each see only
	// their own rows. NO KEY UPDATE does not conflict with the key locks that
	// inserting the account's balances takes, so it cannot deadlock with them. Rows inserted earlier by the same statement are visible
	// here, so a list inserted at once is checked as a whole.
	if _, err := db.ExecContext(ctx, `
		CREATE OR REPLACE FUNCTION account.check_co_owner_shares() RETURNS trigger AS $$
		DECLARE total numeric;
		BEGIN
			PERFORM 1 FROM account.financial_account WHERE id = NEW.financial_account_id FOR NO KEY UPDATE;
			SELECT COALESCE(SUM(share), 0) + NEW.share INTO total
			FROM account.financial_account_co_owner WHERE financial_account_id = NEW.financial_account_id;
			IF total >= 1 THEN
				RAISE EXCEPTION 'co-owners of financial account % would own % of it: together they must own less than 1, leaving the person a share', NEW.financial_account_id, total;
			END IF;
			RETURN NEW;
		END;
		$$ LANGUAGE plpgsql`); err != nil {
		return fmt.Errorf("install co-owner share function: %w", err)
	}

	// No code path changes or removes a co-owner: this is a backstop against a
	// manual fix that would leave split entries disagreeing with the ratio.
	// Adding a co-owner later is refused by CreateCoOwners, not here. A delete
	// is refused only while the account exists, so deleting the account still
	// cascades to its co-owners.
	if _, err := db.ExecContext(ctx, `
		CREATE OR REPLACE FUNCTION account.prevent_co_owner_change() RETURNS trigger AS $$
		BEGIN
			IF TG_OP = 'UPDATE' OR EXISTS (SELECT 1 FROM account.financial_account WHERE id = OLD.financial_account_id) THEN
				RAISE EXCEPTION 'co-owners of financial account % cannot be changed: settle the account and open a new one', OLD.financial_account_id;
			END IF;
			RETURN OLD;
		END;
		$$ LANGUAGE plpgsql`); err != nil {
		return fmt.Errorf("install co-owner immutability function: %w", err)
	}

	// The table is created only when missing, so a database bootstrapped
	// before joint accounts gets the column here.
	if _, err := db.ExecContext(ctx,
		`ALTER TABLE ledger.ledger_account ADD COLUMN IF NOT EXISTS counterparty_id bigint`,
	); err != nil {
		return fmt.Errorf("add share balance co-owner column: %w", err)
	}

	// A share balance belongs to a co-owner of its own account, which the key
	// on both columns checks; it is skipped for every other ledger account,
	// whose counterparty is NULL. Each co-owner has one per currency, and only
	// a liability, what the account owes them, can be one.
	for _, statement := range []string{
		`ALTER TABLE ledger.ledger_account ADD CONSTRAINT ledger_account_share_balance_check
			CHECK (counterparty_id IS NULL OR (financial_account_id IS NOT NULL AND kind = 'liability'))`,
		`ALTER TABLE ledger.ledger_account ADD CONSTRAINT ledger_account_co_owner_fkey
			FOREIGN KEY (financial_account_id, counterparty_id)
			REFERENCES account.financial_account_co_owner (financial_account_id, counterparty_id) ON DELETE RESTRICT`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil && !isDuplicateConstraintError(err) {
			return fmt.Errorf("install share balance constraint: %w", err)
		}
	}
	if _, err := db.ExecContext(ctx, `CREATE UNIQUE INDEX IF NOT EXISTS ledger_account_share_balance_key
		ON ledger.ledger_account (financial_account_id, currency_id, counterparty_id) WHERE counterparty_id IS NOT NULL`); err != nil {
		return fmt.Errorf("install share balance key: %w", err)
	}

	if _, err := db.ExecContext(ctx, `
		DROP TRIGGER IF EXISTS check_co_owner_shares ON account.financial_account_co_owner;
		CREATE TRIGGER check_co_owner_shares
		BEFORE INSERT ON account.financial_account_co_owner
		FOR EACH ROW EXECUTE FUNCTION account.check_co_owner_shares();
		DROP TRIGGER IF EXISTS prevent_co_owner_change ON account.financial_account_co_owner;
		CREATE TRIGGER prevent_co_owner_change
		BEFORE UPDATE OR DELETE ON account.financial_account_co_owner
		FOR EACH ROW EXECUTE FUNCTION account.prevent_co_owner_change()`); err != nil {
		return fmt.Errorf("install co-owner triggers: %w", err)
	}
	return nil
}
