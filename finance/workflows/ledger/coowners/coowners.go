// Package coowners holds the ledger workflows that manage the co-owners of
// joint accounts.
package coowners

import (
	coowneractivity "github.com/logicorg/ivfs/finance/activities/ledger/coowners"
)

// ca is a (nil) pointer to the co-owner activities struct. It is used to call the activities in the workflow.
var ca = (*coowneractivity.Activities)(nil)
