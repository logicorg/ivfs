import type { Asset, AssetChanges, AssetForm, Holding } from "@/api"

import { addDecimals } from "./decimal"
import { assetKinds } from "./trade"

// unitsByAsset sums each asset's units across every financial account that
// holds it, exactly, as the assets screen lists them.
export function unitsByAsset(holdings: Holding[]): Map<number, string> {
  const units = new Map<number, string>()
  for (const holding of holdings) {
    units.set(holding.assetId, addDecimals(units.get(holding.assetId) ?? "0", holding.units))
  }
  return units
}

// assetKindLabel names a kind as the forms do, or shows it as is when this
// build does not know it.
export function assetKindLabel(kind: Asset["kind"]): string {
  return assetKinds.find((option) => option.value === kind)?.label ?? kind
}

// AssetFormValues are the create and edit forms as typed: every field a
// string, empty for none.
export type AssetFormValues = { name: string; kind: string; ticker: string; isin: string; description: string }

// assetForm is the body that creates the asset typed in. Optional fields are
// trimmed, and an empty one is left out.
export function assetForm(values: AssetFormValues): AssetForm {
  const optional = (value: string) => value.trim() || undefined
  return {
    name: values.name.trim(),
    kind: values.kind as AssetForm["kind"],
    ticker: optional(values.ticker),
    isin: optional(values.isin),
    description: optional(values.description),
  }
}

// assetChanges is the body that makes asset what the edit form holds, with
// only the fields that differ, so saving an untouched form changes nothing.
// An optional field emptied is sent empty, which clears it.
export function assetChanges(asset: Asset, values: Omit<AssetFormValues, "kind">): AssetChanges {
  const changes: AssetChanges = {}
  const name = values.name.trim()
  if (name !== asset.name) {
    changes.name = name
  }
  for (const field of ["ticker", "isin", "description"] as const) {
    const value = values[field].trim()
    if (value !== (asset[field] ?? "")) {
      changes[field] = value
    }
  }
  return changes
}
