package value

import (
	"time"

	avt "github.com/logicorg/ivfs/finance/common/types/assetvaluetypes"
	"github.com/logicorg/ivfs/internal/pkg/temporaltesting"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/model/testhelpers"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func (s *UnitTestSuite) Test_InsertAssetValue() {
	usd := testhelpers.USDollar()
	temporaltesting.Insert(s.T(), s.DB, usd)
	asset := &model.Asset{Name: "test asset", Ticker: new("TASS"), Kind: model.AssetKindStock}
	temporaltesting.Insert(s.T(), s.DB, asset)

	dec1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	hundred := decimal.NewFromInt(100)

	tests := map[string]struct {
		// existing is a value the asset already has, if any.
		existing *model.AssetValue
		params   avt.InsertAssetValueParams
		// wantExisting is whether the existing value is returned instead of a
		// new one.
		wantExisting bool
		wantErr      string
	}{
		"a day with no value": {
			params: avt.InsertAssetValueParams{AssetID: asset.ID, CurrencyID: s.eur.ID, Date: dec1, Value: hundred},
		},
		"the same value on the same day returns the existing one": {
			existing:     &model.AssetValue{AssetID: asset.ID, CurrencyID: s.eur.ID, Value: hundred, ObservedAt: dec1.Add(10 * time.Hour)},
			params:       avt.InsertAssetValueParams{AssetID: asset.ID, CurrencyID: s.eur.ID, Date: dec1, Value: decimal.RequireFromString("100.00")},
			wantExisting: true,
		},
		"another value on the same day": {
			existing: &model.AssetValue{AssetID: asset.ID, CurrencyID: s.eur.ID, Value: hundred, ObservedAt: dec1},
			params:   avt.InsertAssetValueParams{AssetID: asset.ID, CurrencyID: s.eur.ID, Date: dec1, Value: decimal.NewFromInt(101)},
			wantErr:  "resource AssetValue conflict: a value for 2026-12-01 already exists",
		},
		"another currency on the same day": {
			existing: &model.AssetValue{AssetID: asset.ID, CurrencyID: s.eur.ID, Value: hundred, ObservedAt: dec1},
			params:   avt.InsertAssetValueParams{AssetID: asset.ID, CurrencyID: usd.ID, Date: dec1, Value: hundred},
			wantErr:  "resource AssetValue conflict: a value for 2026-12-01 already exists",
		},
		"the last instant of the day before": {
			existing: &model.AssetValue{AssetID: asset.ID, CurrencyID: s.eur.ID, Value: hundred, ObservedAt: dec1},
			params:   avt.InsertAssetValueParams{AssetID: asset.ID, CurrencyID: s.eur.ID, Date: dec1.Add(-time.Microsecond), Value: decimal.NewFromInt(99)},
		},
		"a date in another zone counts by its UTC day": {
			existing: &model.AssetValue{AssetID: asset.ID, CurrencyID: s.eur.ID, Value: hundred, ObservedAt: dec1},
			params: avt.InsertAssetValueParams{
				AssetID: asset.ID, CurrencyID: s.eur.ID, Value: decimal.NewFromInt(99),
				Date: time.Date(2026, 12, 2, 0, 30, 0, 0, time.FixedZone("UTC+2", 2*60*60)),
			},
			wantErr: "a value for 2026-12-01 already exists",
		},
		"the most decimal places the column keeps": {
			params: avt.InsertAssetValueParams{AssetID: asset.ID, CurrencyID: s.eur.ID, Date: dec1, Value: decimal.RequireFromString("0.12345678")},
		},
		"more decimal places than the column keeps": {
			params:  avt.InsertAssetValueParams{AssetID: asset.ID, CurrencyID: s.eur.ID, Date: dec1, Value: decimal.RequireFromString("0.123456789")},
			wantErr: "invalid parameter: value 0.123456789 has more than 8 decimal places",
		},
		"no asset": {
			params:  avt.InsertAssetValueParams{CurrencyID: s.eur.ID, Date: dec1, Value: hundred},
			wantErr: "validation error",
		},
		"unknown asset": {
			params:  avt.InsertAssetValueParams{AssetID: 999999, CurrencyID: s.eur.ID, Date: dec1, Value: hundred},
			wantErr: "resource Asset not found",
		},
		"unknown currency": {
			params:  avt.InsertAssetValueParams{AssetID: asset.ID, CurrencyID: 999999, Date: dec1, Value: hundred},
			wantErr: "resource Currency not found",
		},
	}

	for name, tc := range tests {
		if tc.existing != nil {
			temporaltesting.Insert(s.T(), s.DB, tc.existing)
		}

		s.Run(name, func() {
			res, err := s.Env.ExecuteActivity(s.av.InsertAssetValue, tc.params)
			if tc.wantErr != "" {
				require.ErrorContains(s.T(), err, tc.wantErr)
				return
			}
			require.NoError(s.T(), err)

			var result avt.InsertAssetValueResult
			require.NoError(s.T(), res.Get(&result))
			if tc.wantExisting {
				require.Equal(s.T(), tc.existing.ID, result.ID)
				return
			}

			var stored model.AssetValue
			temporaltesting.Retrieve(s.T(), s.DB, &stored, result.ID)
			require.Equal(s.T(), tc.params.AssetID, stored.AssetID)
			require.Equal(s.T(), tc.params.CurrencyID, stored.CurrencyID)
			require.True(s.T(), tc.params.Value.Equal(stored.Value), "stored %s", stored.Value)
			require.True(s.T(), tc.params.Date.Equal(stored.ObservedAt), "stored %s", stored.ObservedAt)
		})

		temporaltesting.DeleteWhere(s.T(), s.DB, (*model.AssetValue)(nil), "asset_id = ?", asset.ID)
	}
}

func (s *UnitTestSuite) Test_InsertAssetValue_Idempotency() {
	asset := &model.Asset{Name: "test asset idempotency", Ticker: new("TASI"), Kind: model.AssetKindStock}
	temporaltesting.Insert(s.T(), s.DB, asset)

	params := avt.InsertAssetValueParams{
		AssetID:    asset.ID,
		CurrencyID: s.eur.ID,
		Value:      decimal.NewFromInt(100),
		Date:       time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	}

	var ids []int64
	for range 2 {
		res, err := s.Env.ExecuteActivity(s.av.InsertAssetValue, params)
		require.NoError(s.T(), err)
		var result avt.InsertAssetValueResult
		require.NoError(s.T(), res.Get(&result))
		ids = append(ids, result.ID)
	}
	require.Equal(s.T(), ids[0], ids[1])

	var stored []model.AssetValue
	require.NoError(s.T(), s.DB.NewSelect().Model(&stored).Where("asset_id = ?", asset.ID).Scan(s.T().Context()))
	require.Len(s.T(), stored, 1)
	require.True(s.T(), params.Value.Equal(stored[0].Value))
	require.True(s.T(), params.Date.Equal(stored[0].ObservedAt))
}
