package temporaltesting

import (
	"testing"

	"github.com/logicorg/ivfs/pkg/model"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
)

// InsertCoOwners makes an account joint. Insert cannot do it: a co-owner has
// no id to return. The rows cannot be deleted on their own either, so a test
// removes them by deleting the account.
func InsertCoOwners(t *testing.T, db *bun.DB, coOwners ...model.FinancialAccountCoOwner) {
	t.Helper()

	if len(coOwners) == 0 {
		return
	}
	_, err := db.NewInsert().Model(&coOwners).Exec(t.Context())
	require.NoError(t, err)
}
