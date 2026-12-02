package assetvalues

import (
	"testing"
	"time"

	"github.com/logicorg/ivfs/finance/activities/asset/value"
	avt "github.com/logicorg/ivfs/finance/common/types/assetvaluetypes"
	"github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"go.temporal.io/sdk/testsuite"
)

type ListWorkflowUnitTestSuite struct {
	suite.Suite
	testsuite.WorkflowTestSuite
}

func TestListWorkflowUnitTestSuite(t *testing.T) {
	suite.Run(t, new(ListWorkflowUnitTestSuite))
}

func (s *ListWorkflowUnitTestSuite) TestListAssetValues() {
	observed := &model.AssetValue{
		ID: 1, AssetID: 7, CurrencyID: 1, Value: decimal.NewFromInt(100),
		ObservedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	}

	tests := map[string]struct {
		params  avt.RetrieveAssetValuesParams
		values  []*model.AssetValue
		err     error
		wantErr string
	}{
		"the asset's values": {
			params: avt.RetrieveAssetValuesParams{AssetID: 7},
			values: []*model.AssetValue{observed},
		},
		"an asset with none": {
			params: avt.RetrieveAssetValuesParams{AssetID: 7},
			values: []*model.AssetValue{},
		},
		"no asset": {
			params:  avt.RetrieveAssetValuesParams{},
			err:     errors.ErrMissingRequiredParameter{Parameters: []string{"AssetID"}},
			wantErr: "AssetID",
		},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			env := s.NewTestWorkflowEnvironment()
			var ava *value.AssetValueActivity
			env.OnActivity(ava.RetrieveAssetValues, mock.Anything, tc.params).
				Return(&avt.RetrieveAssetValuesResult{AssetValues: tc.values}, tc.err)

			env.ExecuteWorkflow(ListAssetValues, tc.params)

			if tc.wantErr != "" {
				require.ErrorContains(s.T(), env.GetWorkflowError(), tc.wantErr)
				return
			}
			require.NoError(s.T(), env.GetWorkflowError())
			var result avt.RetrieveAssetValuesResult
			require.NoError(s.T(), env.GetWorkflowResult(&result))
			require.Len(s.T(), result.AssetValues, len(tc.values))
			for i, want := range tc.values {
				require.Equal(s.T(), want.ID, result.AssetValues[i].ID)
				require.True(s.T(), want.Value.Equal(result.AssetValues[i].Value))
				require.True(s.T(), want.ObservedAt.Equal(result.AssetValues[i].ObservedAt))
			}
		})
	}
}
