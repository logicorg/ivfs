package asset

import (
	"github.com/logicorg/ivfs/finance/common/types/assettypes"
	"github.com/logicorg/ivfs/internal/pkg/temporaltesting"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/stretchr/testify/require"
)

// Test_UpdateAsset checks that only the flagged fields change, that the
// optional ones can be cleared, with none or a blank value, that a blank name,
// a taken name in any case, and a taken ISIN are refused without writing, and
// that running an update twice leaves the asset as one run does.
func (s *UnitTestSuite) Test_UpdateAsset() {
	tests := map[string]struct {
		// params is completed with the asset's id when FindBy is empty.
		params    assettypes.UpdateAssetParams
		want      model.Asset
		wantError string
	}{
		"rename": {
			params: assettypes.UpdateAssetParams{Name: ptr.NewPtr("Vanguard All-World")},
			want:   model.Asset{Name: "Vanguard All-World", Ticker: ptr.NewPtr("VWCE"), ISIN: ptr.NewPtr("IE00BK5BQT80"), Description: ptr.NewPtr("acc")},
		},
		"set every optional field": {
			params: assettypes.UpdateAssetParams{
				Ticker: ptr.NewPtr("VWRA"), UpdateTicker: true,
				ISIN: ptr.NewPtr("IE00BK5BQT81"), UpdateISIN: true,
				Description: ptr.NewPtr("dist"), UpdateDescription: true,
			},
			want: model.Asset{Name: "VWCE", Ticker: ptr.NewPtr("VWRA"), ISIN: ptr.NewPtr("IE00BK5BQT81"), Description: ptr.NewPtr("dist")},
		},
		"clear every optional field": {
			params: assettypes.UpdateAssetParams{UpdateTicker: true, UpdateISIN: true, UpdateDescription: true},
			want:   model.Asset{Name: "VWCE"},
		},
		"clear an ISIN with a blank one": {
			params: assettypes.UpdateAssetParams{ISIN: ptr.NewPtr(" "), UpdateISIN: true},
			want:   model.Asset{Name: "VWCE", Ticker: ptr.NewPtr("VWCE"), Description: ptr.NewPtr("acc")},
		},
		"a name with surrounding space": {
			params: assettypes.UpdateAssetParams{Name: ptr.NewPtr("  All-World ")},
			want:   model.Asset{Name: "All-World", Ticker: ptr.NewPtr("VWCE"), ISIN: ptr.NewPtr("IE00BK5BQT80"), Description: ptr.NewPtr("acc")},
		},
		"an unflagged field is kept": {
			params: assettypes.UpdateAssetParams{ISIN: ptr.NewPtr("IE00BK5BQT81")},
			want:   model.Asset{Name: "VWCE", Ticker: ptr.NewPtr("VWCE"), ISIN: ptr.NewPtr("IE00BK5BQT80"), Description: ptr.NewPtr("acc")},
		},
		"find by ISIN": {
			params: assettypes.UpdateAssetParams{FindBy: assettypes.RetrieveAssetParams{ISIN: "IE00BK5BQT80"}, Name: ptr.NewPtr("All-World")},
			want:   model.Asset{Name: "All-World", Ticker: ptr.NewPtr("VWCE"), ISIN: ptr.NewPtr("IE00BK5BQT80"), Description: ptr.NewPtr("acc")},
		},
		"its own name in another case": {
			params: assettypes.UpdateAssetParams{Name: ptr.NewPtr("vwce")},
			want:   model.Asset{Name: "vwce", Ticker: ptr.NewPtr("VWCE"), ISIN: ptr.NewPtr("IE00BK5BQT80"), Description: ptr.NewPtr("acc")},
		},
		"a blank name": {
			params:    assettypes.UpdateAssetParams{Name: ptr.NewPtr("  ")},
			wantError: "missing required parameters: Name",
		},
		"a name another asset has": {
			params:    assettypes.UpdateAssetParams{Name: ptr.NewPtr("Gold")},
			wantError: "resource Asset conflict",
		},
		"a name another asset has, in another case": {
			params:    assettypes.UpdateAssetParams{Name: ptr.NewPtr("gold")},
			wantError: "resource Asset conflict",
		},
		"an ISIN another asset has": {
			params:    assettypes.UpdateAssetParams{ISIN: ptr.NewPtr("XC0009655157"), UpdateISIN: true},
			wantError: "resource Asset conflict",
		},
		"an asset that does not exist": {
			params:    assettypes.UpdateAssetParams{FindBy: assettypes.RetrieveAssetParams{ID: 999999}, Name: ptr.NewPtr("x")},
			wantError: "not found",
		},
		"a negative id": {
			params:    assettypes.UpdateAssetParams{FindBy: assettypes.RetrieveAssetParams{ID: -1}, Name: ptr.NewPtr("x")},
			wantError: "ID must be greater than or equal to 0",
		},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			asset := &model.Asset{Name: "VWCE", Kind: model.AssetKindETF, Ticker: ptr.NewPtr("VWCE"), ISIN: ptr.NewPtr("IE00BK5BQT80"), Description: ptr.NewPtr("acc")}
			other := &model.Asset{Name: "Gold", Kind: model.AssetKindCommodity, ISIN: ptr.NewPtr("XC0009655157")}
			temporaltesting.Insert(s.T(), s.DB, asset)
			temporaltesting.Insert(s.T(), s.DB, other)
			defer temporaltesting.Delete(s.T(), s.DB, (*model.Asset)(nil), other.ID)
			defer temporaltesting.Delete(s.T(), s.DB, (*model.Asset)(nil), asset.ID)

			params := tc.params
			if params.FindBy == (assettypes.RetrieveAssetParams{}) {
				params.FindBy.ID = asset.ID
			}

			// A second run is a retry: it must leave the asset as the first did.
			for range 2 {
				activityResult, err := s.Env.ExecuteActivity(s.aa.UpdateAsset, params)
				if tc.wantError != "" {
					require.ErrorContains(s.T(), err, tc.wantError)
					stored := &model.Asset{}
					temporaltesting.Retrieve(s.T(), s.DB, stored, asset.ID)
					require.Equal(s.T(), "VWCE", stored.Name)
					require.Equal(s.T(), ptr.NewPtr("IE00BK5BQT80"), stored.ISIN)
					return
				}
				require.NoError(s.T(), err)
				var result assettypes.UpdateAssetResult
				require.NoError(s.T(), activityResult.Get(&result))
				require.Equal(s.T(), asset.ID, result.ID)

				stored := &model.Asset{}
				temporaltesting.Retrieve(s.T(), s.DB, stored, asset.ID)
				require.Equal(s.T(), tc.want.Name, stored.Name)
				require.Equal(s.T(), model.AssetKindETF, stored.Kind)
				require.Equal(s.T(), tc.want.Ticker, stored.Ticker)
				require.Equal(s.T(), tc.want.ISIN, stored.ISIN)
				require.Equal(s.T(), tc.want.Description, stored.Description)
			}
		})
	}
}
