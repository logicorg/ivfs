package asset

import (
	"context"
	"fmt"
	"strings"

	at "github.com/logicorg/ivfs/finance/common/types/assettypes"
	"github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/sqllib"
	"github.com/uptrace/bun"
)

// InsertAsset is an activity that inserts an asset in the database, or
// returns the one with its name, compared ignoring case, unchanged. An asset
// with no kind is stored as other, since nothing reads an empty kind. An ISIN
// another asset has is a conflict.
func (a *AssetActivity) InsertAsset(
	ctx context.Context,
	params at.InsertAssetParams,
) (*at.InsertAssetResult, error) {
	name := strings.TrimSpace(params.Name)
	if name == "" {
		return nil, errors.ErrMissingRequiredParameter{Parameters: []string{"Name"}}
	}

	db, err := a.Pools.For(ctx)
	if err != nil {
		return nil, err
	}

	existing, err := findAssetByName(ctx, db, name)
	if err != nil || existing != nil {
		return existing, err
	}

	kind := params.Kind
	if kind == "" {
		kind = model.AssetKindOther
	}
	asset := &model.Asset{
		Name:        name,
		Kind:        kind,
		Description: blankToNil(params.Description),
		Ticker:      blankToNil(params.Ticker),
		ISIN:        blankToNil(params.ISIN),
	}
	_, err = db.NewInsert().Model(asset).Returning("id").Exec(ctx)
	if conflict := sqllib.AlreadyExists(err, "Asset"); conflict != nil {
		// Either a concurrent create inserted the same name after the lookup
		// above, and its asset is the one to return, or the ISIN is taken.
		existing, err := findAssetByName(ctx, db, name)
		if err != nil || existing != nil {
			return existing, err
		}
		return nil, conflict
	}
	if err != nil {
		return nil, fmt.Errorf("insert asset: %w", err)
	}

	return &at.InsertAssetResult{ID: asset.ID}, nil
}

// findAssetByName is the asset with name, or none.
func findAssetByName(ctx context.Context, db bun.IDB, name string) (*at.InsertAssetResult, error) {
	existing := &model.Asset{}
	err := model.FindAssetByNameQuery(db, name).Scan(ctx, existing)
	if sqllib.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("retrieve asset %q: %w", name, err)
	}
	return &at.InsertAssetResult{ID: existing.ID}, nil
}
