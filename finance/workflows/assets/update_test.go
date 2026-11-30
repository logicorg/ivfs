package assets

import (
	"testing"

	"github.com/logicorg/ivfs/finance/activities/asset"
	at "github.com/logicorg/ivfs/finance/common/types/assettypes"
	"github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"go.temporal.io/sdk/testsuite"
)

type UpdateWorkflowUnitTestSuite struct {
	suite.Suite
	testsuite.WorkflowTestSuite
}

func TestUpdateWorkflowUnitTestSuite(t *testing.T) {
	suite.Run(t, new(UpdateWorkflowUnitTestSuite))
}

// TestUpdateAsset checks that the params reach UpdateAsset as they are, ISIN
// included, and that its failures fail the workflow.
func (s *UpdateWorkflowUnitTestSuite) TestUpdateAsset() {
	tests := map[string]struct {
		params    at.UpdateAssetParams
		err       error
		wantError string
	}{
		"rename": {
			params: at.UpdateAssetParams{FindBy: at.RetrieveAssetParams{ID: 1}, Name: ptr.NewPtr("All-World")},
		},
		"set and clear optional fields": {
			params: at.UpdateAssetParams{
				FindBy: at.RetrieveAssetParams{ID: 1},
				ISIN:   ptr.NewPtr("IE00BK5BQT80"), UpdateISIN: true,
				UpdateTicker: true,
			},
		},
		"an asset that does not exist": {
			params:    at.UpdateAssetParams{FindBy: at.RetrieveAssetParams{ID: 99}, Name: ptr.NewPtr("All-World")},
			err:       errors.ErrNotFound{ResourceType: "Asset"},
			wantError: "resource Asset not found",
		},
		"an ISIN another asset has": {
			params:    at.UpdateAssetParams{FindBy: at.RetrieveAssetParams{ID: 1}, ISIN: ptr.NewPtr("XC0009655157"), UpdateISIN: true},
			err:       errors.ErrResourceConflict{ResourceType: "Asset", Reason: "Key (isin)=(XC0009655157) already exists."},
			wantError: "resource Asset conflict",
		},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			env := s.NewTestWorkflowEnvironment()
			aa := asset.AssetActivity{}
			var result *at.UpdateAssetResult
			if tc.err == nil {
				result = &at.UpdateAssetResult{ID: tc.params.FindBy.ID}
			}
			env.OnActivity(aa.UpdateAsset, mock.Anything, tc.params).Return(result, tc.err).Once()

			env.ExecuteWorkflow(UpdateAsset, tc.params)

			env.AssertExpectations(s.T())
			if tc.wantError != "" {
				require.ErrorContains(s.T(), env.GetWorkflowError(), tc.wantError)
				return
			}
			require.NoError(s.T(), env.GetWorkflowError())
			var got *at.UpdateAssetResult
			require.NoError(s.T(), env.GetWorkflowResult(&got))
			require.Equal(s.T(), result, got)
		})
	}
}
