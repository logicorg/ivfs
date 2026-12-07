import { describe, expect, it } from "vitest"

import type { AccountForm } from "@/api"

import { newAccountForm, openAccountForm, type OpenAccountFormValues } from "./open-account"

const revolut: OpenAccountFormValues = {
  type: "bank",
  institutionName: "Revolut",
  accountName: "",
  currencies: [{ code: "EUR", openingBalance: "1200.50" }],
  openingBalancesAt: "",
  coOwners: [],
}
const joint: OpenAccountFormValues = { ...revolut, coOwners: [{ name: "Anna", share: "0.5" }] }

describe("openAccountForm", () => {
  const cases: { name: string; values: OpenAccountFormValues; wantErrors: string[] }[] = [
    { name: "a bank account", values: revolut, wantErrors: [] },
    { name: "a wallet, with no institution", values: { ...revolut, type: "cash", institutionName: "" }, wantErrors: [] },
    { name: "a real asset, with no institution", values: { ...revolut, type: "real_asset", institutionName: "" }, wantErrors: [] },
    { name: "a loan with no institution", values: { ...revolut, type: "loan", institutionName: "" }, wantErrors: ["institutionName"] },
    { name: "an overdraft", values: { ...revolut, currencies: [{ code: "EUR", openingBalance: "-30" }] }, wantErrors: [] },
    { name: "no opening balance", values: { ...revolut, currencies: [{ code: "EUR", openingBalance: "" }] }, wantErrors: [] },
    { name: "a bank account with no institution", values: { ...revolut, institutionName: " " }, wantErrors: ["institutionName"] },
    { name: "a currency not chosen", values: { ...revolut, currencies: [{ code: "", openingBalance: "" }] }, wantErrors: ["currencies.0.code"] },
    {
      name: "an amount with a thousands separator",
      values: { ...revolut, currencies: [{ code: "EUR", openingBalance: "1,200" }] },
      wantErrors: ["currencies.0.openingBalance"],
    },
    { name: "no currencies", values: { ...revolut, currencies: [] }, wantErrors: ["currencies"] },
    { name: "a joint account", values: joint, wantErrors: [] },
    {
      name: "two co-owners leaving the person a part",
      values: { ...revolut, coOwners: [{ name: "Anna", share: ".3" }, { name: "Ben", share: "0.25" }] },
      wantErrors: [],
    },
    { name: "a co-owner with no name", values: { ...joint, coOwners: [{ name: " ", share: "0.5" }] }, wantErrors: ["coOwners.0.name"] },
    {
      name: "shares that are not a fraction below 1",
      values: { ...revolut, coOwners: [{ name: "Anna", share: "1" }, { name: "Ben", share: "0" }, { name: "Cleo", share: "50%" }] },
      wantErrors: ["coOwners.0.share", "coOwners.1.share", "coOwners.2.share"],
    },
    {
      name: "shares that leave the person nothing",
      values: { ...revolut, coOwners: [{ name: "Anna", share: "0.5" }, { name: "Ben", share: "0.50" }] },
      wantErrors: ["coOwners"],
    },
  ]

  for (const { name, values, wantErrors } of cases) {
    it(name, () => {
      const result = openAccountForm.safeParse(values)
      expect(result.error?.issues.map((issue) => issue.path.join(".")) ?? []).toEqual(wantErrors)
    })
  }
})

describe("newAccountForm", () => {
  const cases: { name: string; values: OpenAccountFormValues; want: AccountForm }[] = [
    {
      name: "the empty fields left out",
      values: revolut,
      want: { type: "bank", institutionName: "Revolut", currencies: [{ code: "EUR", openingBalance: "1200.50" }] },
    },
    {
      name: "a wallet drops the institution it hid",
      values: { ...revolut, type: "cash", accountName: "Pocket", currencies: [{ code: "EUR", openingBalance: "" }] },
      want: { type: "cash", accountName: "Pocket", currencies: [{ code: "EUR" }] },
    },
    {
      name: "a real asset with no institution leaves it to the gateway",
      values: { ...revolut, type: "real_asset", institutionName: "", accountName: "Home" },
      want: { type: "real_asset", accountName: "Home", currencies: [{ code: "EUR", openingBalance: "1200.50" }] },
    },
    {
      name: "a joint account with its co-owners",
      values: joint,
      want: {
        type: "bank",
        institutionName: "Revolut",
        currencies: [{ code: "EUR", openingBalance: "1200.50" }],
        coOwners: [{ name: "Anna", share: "0.5" }],
      },
    },
    {
      name: "co-owners dropped from a type that cannot be joint",
      values: { ...joint, type: "brokerage" },
      want: { type: "brokerage", institutionName: "Revolut", currencies: [{ code: "EUR", openingBalance: "1200.50" }] },
    },
    {
      name: "the day as its start in the browser's time zone",
      values: { ...revolut, openingBalancesAt: "2026-01-31" },
      want: {
        type: "bank",
        institutionName: "Revolut",
        currencies: [{ code: "EUR", openingBalance: "1200.50" }],
        openingBalancesAt: new Date(2026, 0, 31).toISOString(),
      },
    },
  ]

  for (const { name, values, want } of cases) {
    it(name, () => {
      expect(newAccountForm(values)).toEqual(want)
    })
  }
})
