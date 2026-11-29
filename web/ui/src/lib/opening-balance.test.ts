import { describe, expect, it } from "vitest"

import type { Balance } from "@/api"

import { canHaveOpeningBalance, dayOf, isNoOpeningBalance, newOpeningBalanceForm, openingBalanceForm } from "./opening-balance"

const balance = (extra: Partial<Balance> = {}): Balance => ({
  ledgerAccountId: 12,
  ledgerAccountName: "Cash",
  kind: "asset",
  currencyId: 1,
  currencyCode: "EUR",
  balance: "0",
  closed: false,
  ...extra,
})

describe("openingBalanceForm", () => {
  it("takes an amount, negative or zero too", () => {
    for (const amount of ["1200.50", "-20", "0"]) {
      expect(openingBalanceForm.safeParse({ amount, at: "" }).success).toBe(true)
    }
  })

  it("asks for an amount", () => {
    expect(openingBalanceForm.safeParse({ amount: "", at: "" }).success).toBe(false)
    expect(openingBalanceForm.safeParse({ amount: "1,200", at: "" }).success).toBe(false)
  })
})

describe("newOpeningBalanceForm", () => {
  it("sends the start of the chosen day", () => {
    expect(newOpeningBalanceForm({ amount: "10", at: "2026-01-31" })).toEqual({
      amount: "10",
      at: new Date("2026-01-31T00:00").toISOString(),
    })
  })

  it("leaves the date out for now", () => {
    expect(newOpeningBalanceForm({ amount: "10", at: "" })).toEqual({ amount: "10", at: undefined })
  })
})

describe("dayOf", () => {
  it("is the local day of an instant", () => {
    expect(dayOf(new Date("2026-01-31T00:00").toISOString())).toBe("2026-01-31")
  })
})

describe("canHaveOpeningBalance", () => {
  it("offers it on an open asset or liability", () => {
    expect(canHaveOpeningBalance(balance())).toBe(true)
    expect(canHaveOpeningBalance(balance({ kind: "liability", ledgerAccountName: "Card balance" }))).toBe(true)
  })

  it("does not on Investments, a closed balance, or another kind", () => {
    expect(canHaveOpeningBalance(balance({ ledgerAccountName: "Investments" }))).toBe(false)
    expect(canHaveOpeningBalance(balance({ closed: true }))).toBe(false)
    expect(canHaveOpeningBalance(balance({ kind: "expense", ledgerAccountName: "Expenses" }))).toBe(false)
  })
})

describe("isNoOpeningBalance", () => {
  it("is a 404", () => {
    expect(isNoOpeningBalance({ status: 404, title: "Not Found" })).toBe(true)
  })

  it("is not another failure", () => {
    expect(isNoOpeningBalance({ status: 500, title: "Internal Server Error" })).toBe(false)
    expect(isNoOpeningBalance(new TypeError("fetch failed"))).toBe(false)
  })
})
