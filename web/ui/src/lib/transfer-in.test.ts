import { describe, expect, it } from "vitest"

import type { TransferInForm } from "@/api"

import { newAsset } from "./trade"
import { hasCost, newTransferIn, transferInForm, type TransferInFormValues } from "./transfer-in"

const unknownCost: TransferInFormValues = {
  financialAccountId: "3",
  assetId: "8",
  assetName: "",
  assetTicker: "",
  assetKind: "",
  units: "10",
  amount: "",
  currencyCode: "",
  source: "opening",
  occurredOn: "",
  description: "",
  tagIds: [],
}

const atCost: TransferInFormValues = { ...unknownCost, amount: "900.00", currencyCode: "EUR" }

describe("transferInForm", () => {
  const cases: { name: string; values: TransferInFormValues; wantErrors: string[] }[] = [
    { name: "of an unknown cost", values: unknownCost, wantErrors: [] },
    { name: "at its cost", values: atCost, wantErrors: [] },
    { name: "a contribution", values: { ...atCost, source: "contribution" }, wantErrors: [] },
    { name: "a zero cost needs no currency", values: { ...unknownCost, amount: "0" }, wantErrors: [] },
    {
      name: "nothing chosen",
      values: { ...unknownCost, financialAccountId: "", assetId: "" },
      wantErrors: ["financialAccountId", "assetId"],
    },
    { name: "a new asset with no name or kind", values: { ...unknownCost, assetId: newAsset }, wantErrors: ["assetName", "assetKind"] },
    { name: "zero units", values: { ...unknownCost, units: "0" }, wantErrors: ["units"] },
    { name: "a cost that is not a number", values: { ...unknownCost, amount: "9,00" }, wantErrors: ["amount"] },
    { name: "a negative cost", values: { ...unknownCost, amount: "-5" }, wantErrors: ["amount"] },
    {
      name: "a padded cost still needs a currency",
      values: { ...unknownCost, amount: " 900 " },
      wantErrors: ["currencyCode"],
    },
    {
      name: "a cost with no currency or source",
      values: { ...atCost, currencyCode: "", source: "" },
      wantErrors: ["currencyCode", "source"],
    },
  ]

  for (const { name, values, wantErrors } of cases) {
    it(name, () => {
      const result = transferInForm.safeParse(values)
      expect(result.error?.issues.map((issue) => issue.path.join(".")) ?? []).toEqual(wantErrors)
    })
  }
})

describe("newTransferIn", () => {
  const now = new Date("2026-02-01T09:30:00Z")
  const base: TransferInForm = {
    idempotencyKey: "key",
    financialAccountId: 3,
    assetId: 8,
    units: "10",
    amount: undefined,
    currencyCode: undefined,
    source: undefined,
    occurredAt: "2026-02-01T09:30:00.000Z",
    description: undefined,
    tagIds: undefined,
  }
  const cases: { name: string; values: TransferInFormValues; assetId: number; want: TransferInForm }[] = [
    {
      name: "of an unknown cost, leaving out what only a cost needs",
      values: { ...unknownCost, currencyCode: "EUR", tagIds: [5] },
      assetId: 8,
      want: base,
    },
    { name: "a zero cost is an unknown one", values: { ...atCost, amount: "0.00" }, assetId: 8, want: base },
    {
      name: "at its cost, on a day, with a note and tags, of the asset just created",
      values: { ...atCost, occurredOn: "2026-01-01", description: "held before tracking", tagIds: [5, 3] },
      assetId: 9,
      want: {
        ...base,
        assetId: 9,
        amount: "900.00",
        currencyCode: "EUR",
        source: "opening",
        occurredAt: new Date("2026-01-01T00:00").toISOString(),
        description: "held before tracking",
        tagIds: [5, 3],
      },
    },
  ]

  for (const { name, values, assetId, want } of cases) {
    it(name, () => {
      expect(newTransferIn(values, assetId, "key", now)).toEqual(want)
    })
  }
})

describe("hasCost", () => {
  const cases: { amount: string; want: boolean }[] = [
    { amount: "", want: false },
    { amount: "0.00", want: false },
    { amount: "9,00", want: false },
    { amount: "900", want: true },
    { amount: " 900 ", want: true },
  ]

  for (const { amount, want } of cases) {
    it(JSON.stringify(amount), () => {
      expect(hasCost({ amount })).toBe(want)
    })
  }
})
