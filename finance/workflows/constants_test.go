package workflows

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetDefaultActivityOptions(t *testing.T) {
	defaults := slices.Clone(DefaultActivityOptions.RetryPolicy.NonRetryableErrorTypes)
	withoutNotFound := slices.DeleteFunc(slices.Clone(defaults), func(errorType string) bool { return errorType == "ErrNotFound" })

	tt := []struct {
		name string
		opts []Opts
		want []string
	}{
		{name: "the defaults", want: defaults},
		{name: "not found is not retried", opts: []Opts{{}}, want: defaults},
		{name: "not found is retried", opts: []Opts{{RetryableNotFound: true}}, want: withoutNotFound},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			got := GetDefaultActivityOptions(tc.opts...)
			assert.Equal(t, tc.want, got.RetryPolicy.NonRetryableErrorTypes)

			// A caller changing its copy must leave the defaults alone.
			got.RetryPolicy.MaximumAttempts = 99
			got.RetryPolicy.NonRetryableErrorTypes = append(got.RetryPolicy.NonRetryableErrorTypes[:0], "Changed")
			assert.Equal(t, int32(5), DefaultActivityOptions.RetryPolicy.MaximumAttempts)
			assert.Equal(t, defaults, DefaultActivityOptions.RetryPolicy.NonRetryableErrorTypes)
		})
	}
}
