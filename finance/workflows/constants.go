// Package workflows contains the finance related Temporal workflows
package workflows

import (
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

var (
	// NonRetryableErrorTypes are the domain failures a retry cannot fix, for
	// workflows that set a retry policy of their own.
	NonRetryableErrorTypes = []string{
		"ValidationError",
		"ErrInvalidParameter",
		"ErrMissingRequiredParameter",
		"ErrNotFound",
		"ErrResourceClosed",
		"ErrResourceConflict",
		"ErrUnauthenticated",
	}

	// DefaultActivityOptions are the default options for activity execution.
	DefaultActivityOptions = workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:        time.Second,
			BackoffCoefficient:     2.0,
			MaximumInterval:        10 * time.Second,
			MaximumAttempts:        5,
			NonRetryableErrorTypes: NonRetryableErrorTypes,
		},
	}
)

// Opts adjusts the default activity options.
type Opts struct {
	// RetryableNotFound retries an activity that fails with ErrNotFound, for
	// one that may run before what it looks for has been written.
	RetryableNotFound bool
}

// GetDefaultActivityOptions returns a copy of DefaultActivityOptions, adjusted
// by opts. The copy has a retry policy of its own, so a caller that changes it
// does not change the defaults of every other workflow.
func GetDefaultActivityOptions(opts ...Opts) workflow.ActivityOptions {
	ao := DefaultActivityOptions
	policy := *ao.RetryPolicy
	policy.NonRetryableErrorTypes = make([]string, 0, len(policy.NonRetryableErrorTypes))
	for _, errorType := range ao.RetryPolicy.NonRetryableErrorTypes {
		if errorType == "ErrNotFound" && len(opts) > 0 && opts[0].RetryableNotFound {
			continue
		}
		policy.NonRetryableErrorTypes = append(policy.NonRetryableErrorTypes, errorType)
	}
	ao.RetryPolicy = &policy
	return ao
}
