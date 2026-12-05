import { describe, expect, it } from "vitest"

import type { CurrencyFlows } from "@/api"

import { compareCashflows, percentChange, type CurrencyComparison, type PeriodCashflow } from "./cashflow-comparison"
import type { CurrencyPeriod, Period, PeriodRow } from "./period-totals"

// period is a currency's category rows; the totals the comparison does not
// read are left at zero.
const period = (currencyCode: string, ...rows: PeriodRow[]): CurrencyPeriod => ({
  currencyCode,
  income: "0",
  expenses: "0",
  net: "0",
  rows,
})

// flows is a currency's flows, zero unless given.
const flows = (currencyCode: string, fields: Partial<CurrencyFlows> = {}): CurrencyFlows => ({
  currencyId: currencyCode === "EUR" ? 1 : 2,
  currencyCode,
  invested: "0",
  realisedGain: "0",
  realisedLoss: "0",
  gainUnknown: false,
  convertedIn: "0",
  convertedOut: "0",
  borrowed: "0",
  repaid: "0",
  ...fields,
})

const salary = (total: string): PeriodRow => ({ id: 1, name: "Salary", kind: "income", total })
const groceries = (total: string): PeriodRow => ({ id: 2, name: "Groceries", kind: "expense", total })
const travel = (total: string): PeriodRow => ({ id: 3, name: "Travel", kind: "expense", total })
const uncategorized = (total: string): PeriodRow => ({ name: "Uncategorized", kind: "expense", total })

describe("percentChange", () => {
  const cases: { name: string; a: string; b: string; want: string }[] = [
    { name: "a rise", a: "200", b: "250", want: "25" },
    { name: "a fall, rounded to one place", a: "300", b: "200", want: "-33.3" },
    { name: "no change", a: "12.5", b: "12.5", want: "0" },
    { name: "a rise from a negative amount is positive", a: "-100", b: "-50", want: "50" },
    { name: "a rise from zero", a: "0", b: "10", want: "Infinity" },
    { name: "a fall from zero", a: "0", b: "-10", want: "-Infinity" },
    { name: "zero in both", a: "0", b: "0", want: "NaN" },
  ]

  for (const { name, a, b, want } of cases) {
    it(name, () => {
      expect(percentChange(a, b)).toBe(want)
    })
  }
})

describe("compareCashflows", () => {
  const empty = (p: Period): PeriodCashflow => ({ period: p, periods: [], flows: [] })

  const cases: { name: string; a: PeriodCashflow; b: PeriodCashflow; want: CurrencyComparison[] }[] = [
    { name: "nothing in either", a: empty("2026-03"), b: empty("2027-10"), want: [] },
    {
      name: "categories in both, income first, the largest in B first",
      a: { period: "2026-03", periods: [period("EUR", salary("2000"), groceries("300"), travel("100"))], flows: [] },
      b: { period: "2026-04", periods: [period("EUR", salary("2100"), groceries("250"), travel("400"))], flows: [] },
      want: [
        {
          currencyCode: "EUR",
          gainUnknownA: false,
          gainUnknownB: false,
          lines: [
            { key: "income:1", name: "Salary", group: "income", a: "2000", b: "2100", change: "100", percent: "5" },
            { key: "expense:3", name: "Travel", group: "expense", a: "100", b: "400", change: "300", percent: "300" },
            { key: "expense:2", name: "Groceries", group: "expense", a: "300", b: "250", change: "-50", percent: "-16.7" },
          ],
        },
      ],
    },
    {
      name: "a category in only one period is zero in the other",
      a: { period: "2025", periods: [period("EUR", travel("100"))], flows: [] },
      b: { period: "2026", periods: [period("EUR", uncategorized("40"))], flows: [] },
      want: [
        {
          currencyCode: "EUR",
          gainUnknownA: false,
          gainUnknownB: false,
          lines: [
            { key: "expense:", name: "Uncategorized", group: "expense", a: "0", b: "40", change: "40", percent: "Infinity" },
            { key: "expense:3", name: "Travel", group: "expense", a: "100", b: "0", change: "-100", percent: "-100" },
          ],
        },
      ],
    },
    {
      name: "flows follow the categories, and those zero in both are left out",
      a: {
        period: "2026-Q1",
        periods: [period("EUR", groceries("45"))],
        flows: [flows("EUR", { invested: "600", borrowed: "45" })],
      },
      b: {
        period: "2026-Q2",
        periods: [period("EUR", groceries("45"))],
        flows: [flows("EUR", { invested: "-600", realisedGain: "300", gainUnknown: true, borrowed: "45", repaid: "45" })],
      },
      want: [
        {
          currencyCode: "EUR",
          gainUnknownA: false,
          gainUnknownB: true,
          lines: [
            { key: "expense:2", name: "Groceries", group: "expense", a: "45", b: "45", change: "0", percent: "0" },
            { key: "invested", name: "Invested", group: "flow", a: "600", b: "-600", change: "-1200", percent: "-200" },
            { key: "realisedGain", name: "Realised gain", group: "flow", a: "0", b: "300", change: "300", percent: "Infinity" },
            { key: "borrowed", name: "Borrowed", group: "flow", a: "45", b: "45", change: "0", percent: "0" },
            { key: "repaid", name: "Debt repaid", group: "flow", a: "0", b: "45", change: "45", percent: "Infinity" },
          ],
        },
      ],
    },
    {
      name: "a currency in only one period, sorted by code",
      a: { period: "2026-01", periods: [period("USD", groceries("10"))], flows: [] },
      b: { period: "2026-02", periods: [], flows: [flows("EUR", { convertedOut: "300" })] },
      want: [
        {
          currencyCode: "EUR",
          gainUnknownA: false,
          gainUnknownB: false,
          lines: [{ key: "convertedOut", name: "Converted out", group: "flow", a: "0", b: "300", change: "300", percent: "Infinity" }],
        },
        {
          currencyCode: "USD",
          gainUnknownA: false,
          gainUnknownB: false,
          lines: [{ key: "expense:2", name: "Groceries", group: "expense", a: "10", b: "0", change: "-10", percent: "-100" }],
        },
      ],
    },
  ]

  for (const { name, a, b, want } of cases) {
    it(name, () => {
      expect(compareCashflows(a, b)).toEqual(want)
    })
  }

  it("refuses periods of different granularity", () => {
    expect(() => compareCashflows(empty("2026-03"), empty("2025-Q2"))).toThrow("cannot compare 2026-03 with 2025-Q2")
  })
})
