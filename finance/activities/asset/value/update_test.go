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

func (s *UnitTestSuite) Test_UpdateAssetValue() {
	usd := testhelpers.USDollar()
	temporaltesting.Insert(s.T(), s.DB, usd)
	asset := &model.Asset{Name: "test asset", Ticker: new("TASS"), Kind: model.AssetKindStock}
	temporaltesting.Insert(s.T(), s.DB, asset)
	other := &model.Asset{Name: "other asset", Ticker: new("OTHR"), Kind: model.AssetKindStock}
	temporaltesting.Insert(s.T(), s.DB, other)

	dec1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	dec2 := dec1.AddDate(0, 0, 1)
	// The value of the next day, which no case changes.
	neighbour := &model.AssetValue{AssetID: asset.ID, CurrencyID: s.eur.ID, Value: decimal.NewFromInt(50), ObservedAt: dec2}
	temporaltesting.Insert(s.T(), s.DB, neighbour)

	tests := map[string]struct {
		// params change the case's value, dated dec1, unless they name another.
		params  avt.UpdateAssetValueParams
		want    model.AssetValue
		wantErr string
	}{
		"day, currency and value": {
			params: avt.UpdateAssetValueParams{
				AssetID: asset.ID, ObservedAt: new(dec1.AddDate(0, 0, 2)),
				CurrencyID: &usd.ID, Value: new(decimal.NewFromInt(200)),
			},
			want: model.AssetValue{CurrencyID: usd.ID, Value: decimal.NewFromInt(200), ObservedAt: dec1.AddDate(0, 0, 2)},
		},
		"only the value": {
			params: avt.UpdateAssetValueParams{AssetID: asset.ID, Value: new(decimal.NewFromInt(200))},
			want:   model.AssetValue{CurrencyID: s.eur.ID, Value: decimal.NewFromInt(200), ObservedAt: dec1},
		},
		"another time of its own day": {
			params: avt.UpdateAssetValueParams{AssetID: asset.ID, ObservedAt: new(dec1.Add(5 * time.Hour))},
			want:   model.AssetValue{CurrencyID: s.eur.ID, Value: decimal.NewFromInt(100), ObservedAt: dec1.Add(5 * time.Hour)},
		},
		"a day another value has": {
			params:  avt.UpdateAssetValueParams{AssetID: asset.ID, ObservedAt: new(dec2.Add(time.Hour))},
			wantErr: "resource AssetValue conflict: a value for 2026-12-02 already exists",
		},
		"through another asset": {
			params:  avt.UpdateAssetValueParams{AssetID: other.ID, Value: new(decimal.NewFromInt(200))},
			wantErr: "resource AssetValue not found",
		},
		"unknown value": {
			params:  avt.UpdateAssetValueParams{ID: 999999, AssetID: asset.ID, Value: new(decimal.NewFromInt(200))},
			wantErr: "resource AssetValue not found",
		},
		"unknown currency": {
			params:  avt.UpdateAssetValueParams{AssetID: asset.ID, CurrencyID: new(int64(999999))},
			wantErr: "resource Currency not found",
		},
		"more decimal places than the column keeps": {
			params:  avt.UpdateAssetValueParams{AssetID: asset.ID, Value: new(decimal.RequireFromString("0.123456789"))},
			wantErr: "invalid parameter: value 0.123456789 has more than 8 decimal places",
		},
		"no asset": {
			params:  avt.UpdateAssetValueParams{Value: new(decimal.NewFromInt(200))},
			wantErr: "AssetID",
		},
	}

	for name, tc := range tests {
		value := &model.AssetValue{AssetID: asset.ID, CurrencyID: s.eur.ID, Value: decimal.NewFromInt(100), ObservedAt: dec1}
		temporaltesting.Insert(s.T(), s.DB, value)
		params := tc.params
		if params.ID == 0 {
			params.ID = value.ID
		}

		s.Run(name, func() {
			_, err := s.Env.ExecuteActivity(s.av.UpdateAssetValue, params)
			if tc.wantErr != "" {
				require.ErrorContains(s.T(), err, tc.wantErr)
				return
			}
			require.NoError(s.T(), err)

			var stored model.AssetValue
			temporaltesting.Retrieve(s.T(), s.DB, &stored, value.ID)
			require.Equal(s.T(), asset.ID, stored.AssetID)
			require.Equal(s.T(), tc.want.CurrencyID, stored.CurrencyID)
			require.True(s.T(), tc.want.Value.Equal(stored.Value), "stored %s", stored.Value)
			require.True(s.T(), tc.want.ObservedAt.Equal(stored.ObservedAt), "stored %s", stored.ObservedAt)
		})

		temporaltesting.DeleteIgnoreNotFound(s.T(), s.DB, (*model.AssetValue)(nil), value.ID)
	}
}

func (s *UnitTestSuite) Test_UpdateAssetValue_Idempotency() {
	asset := &model.Asset{Name: "test asset idempotency", Ticker: new("TASI"), Kind: model.AssetKindStock}
	temporaltesting.Insert(s.T(), s.DB, asset)
	value := &model.AssetValue{
		AssetID: asset.ID, CurrencyID: s.eur.ID, Value: decimal.NewFromInt(100),
		ObservedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	}
	temporaltesting.Insert(s.T(), s.DB, value)

	moved := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	params := avt.UpdateAssetValueParams{
		ID: value.ID, AssetID: asset.ID, ObservedAt: &moved, Value: new(decimal.NewFromInt(200)),
	}

	var results []avt.UpdateAssetValueResult
	for range 2 {
		res, err := s.Env.ExecuteActivity(s.av.UpdateAssetValue, params)
		require.NoError(s.T(), err)
		var result avt.UpdateAssetValueResult
		require.NoError(s.T(), res.Get(&result))
		results = append(results, result)
	}
	require.Equal(s.T(), results[0].AssetValue.ID, results[1].AssetValue.ID)
	require.True(s.T(), results[0].AssetValue.Value.Equal(results[1].AssetValue.Value))
	require.True(s.T(), results[0].AssetValue.ObservedAt.Equal(results[1].AssetValue.ObservedAt))

	var stored model.AssetValue
	temporaltesting.Retrieve(s.T(), s.DB, &stored, value.ID)
	require.True(s.T(), decimal.NewFromInt(200).Equal(stored.Value))
	require.True(s.T(), moved.Equal(stored.ObservedAt))
}
