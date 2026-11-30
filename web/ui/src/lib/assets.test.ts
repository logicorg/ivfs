import { describe, expect, it } from "vitest"

import type { Asset, Holding } from "@/api"

import { assetChanges, assetForm, assetKindLabel, unitsByAsset } from "./assets"

const holding = (financialAccountId: number, assetId: number, units: string): Holding => ({
  financialAccountId,
  assetId,
  units,
  costBasis: [],
  unknownCostBasis: false,
})

describe("unitsByAsset", () => {
  it("sums an asset's units across accounts exactly", () => {
    const units = unitsByAsset([holding(3, 7, "0.1"), holding(4, 7, "0.2"), holding(3, 8, "-2")])
    expect(units.get(7)).toBe("0.3")
    expect(units.get(8)).toBe("-2")
  })

  it("has nothing for an asset no account holds", () => {
    expect(unitsByAsset([]).get(7)).toBeUndefined()
  })
})

describe("assetKindLabel", () => {
  it("names a known kind", () => {
    expect(assetKindLabel("real_estate")).toBe("Real estate")
  })

  it("shows an unknown kind as is", () => {
    expect(assetKindLabel("art" as Asset["kind"])).toBe("art")
  })
})

describe("assetForm", () => {
  it("trims the fields and leaves out the empty ones", () => {
    expect(assetForm({ name: " Gold ", kind: "commodity", ticker: "", isin: " XC0009655157 ", description: "  " })).toEqual({
      name: "Gold",
      kind: "commodity",
      isin: "XC0009655157",
    })
  })
})

describe("assetChanges", () => {
  const asset: Asset = { id: 7, name: "VWCE", kind: "etf", ticker: "VWCE", isin: "IE00BK5BQT80" }

  it("sends nothing for an untouched form", () => {
    expect(assetChanges(asset, { name: "VWCE", ticker: "VWCE", isin: "IE00BK5BQT80", description: "" })).toEqual({})
  })

  it("sends what changed, an emptied field as empty to clear it", () => {
    expect(assetChanges(asset, { name: "All-World ", ticker: "", isin: "IE00BK5BQT80", description: "acc" })).toEqual({
      name: "All-World",
      ticker: "",
      description: "acc",
    })
  })
})
