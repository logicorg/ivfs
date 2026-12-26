import { describe, expect, it } from "vitest"

import type { Category, CategoryTotal, CurrencyFlows } from "@/api"

import {
  cumulativeNet,
  currencySeries,
  maxOf,
  monthlyStats,
  monthsOf,
  savingsRates,
  seriesBounds,
  seriesMonths,
  shadeOf,
  type CurrencySeries,
  type PeriodData,
} from "./cashflow-series"

const categories: Category[] = [
  { id: 1, name: "Salary", kind: "income" } as Category,
  { id: 2, name: "Home", kind: "expense" } as Category,
  { id: 3, name: "Rent", kind: "expense", parentId: 2 } as Category,
  { id: 4, name: "Food", kind: "expense" } as Category,
]

const total = (categoryId: number | undefined, kind: Category["kind"], amount: string, currencyCode = "EUR"): CategoryTotal =>
  ({ categoryId, kind, currencyId: currencyCode === "EUR" ? 1 : 2, currencyCode, total: amount }) as CategoryTotal

const flows = (fields: Partial<CurrencyFlows> = {}, currencyCode = "EUR"): CurrencyFlows => ({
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

describe("seriesMonths and seriesBounds", () => {
  it("counts back from the last month across a year", () => {
    const months = seriesMonths("2026-02", 3)
    expect(months).toEqual(["2025-12", "2026-01", "2026-02"])
    const bounds = seriesBounds(months)
    expect(bounds).toHaveLength(4)
    expect(bounds[0]).toBe(new Date(2025, 11, 1).toISOString())
    expect(bounds[3]).toBe(new Date(2026, 2, 1).toISOString())
  })
})

describe("monthsOf", () => {
  it("the months the periods start in, oldest first", () => {
    // The bounds are local midnights as the series endpoint takes them.
    const periods = seriesBounds(seriesMonths("2026-03", 3)).slice(0, 3).map((from) => ({ from }))
    expect(monthsOf(periods)).toEqual(["2026-01", "2026-02", "2026-03"])
  })

  it("no periods", () => {
    expect(monthsOf([])).toEqual([])
  })
})

describe("currencySeries", () => {
  const empty: PeriodData = { totals: [], flows: [] }
  const cases: { name: string; periods: PeriodData[]; leaves?: boolean; want: ReturnType<typeof currencySeries> }[] = [
    {
      name: "expenses by month, rolled up, the largest first, with what was saved and invested",
      periods: [
        empty,
        {
          totals: [total(1, "income", "3000"), total(3, "expense", "1000"), total(4, "expense", "400")],
          flows: [flows({ invested: "500" })],
        },
        { totals: [total(1, "income", "3000"), total(4, "expense", "700"), total(undefined, "expense", "50")], flows: [] },
      ],
      want: [
        {
          currencyCode: "EUR",
          expenses: [
            { key: "expense:4", name: "Food", amounts: ["0", "400", "700"], total: "1100" },
            { key: "expense:2", name: "Home", amounts: ["0", "1000", "0"], total: "1000" },
            { key: "expense:", name: "Uncategorized", amounts: ["0", "0", "50"], total: "50" },
          ],
          income: ["0", "3000", "3000"],
          saved: ["0", "1100", "2250"],
          invested: ["0", "500", "0"],
          first: 1,
        },
      ],
    },
    {
      name: "down to the leaves",
      periods: [{ totals: [total(3, "expense", "1000")], flows: [] }],
      leaves: true,
      want: [
        { currencyCode: "EUR", expenses: [{ key: "expense:3", name: "Rent", amounts: ["1000"], total: "1000" }], income: ["0"], saved: ["-1000"], invested: ["0"], first: 0 },
      ],
    },
    {
      name: "drawing on savings and selling investments come out negative, a refund stays on its expense",
      periods: [{ totals: [total(4, "expense", "-30")], flows: [flows({ invested: "-200" })] }],
      want: [
        { currencyCode: "EUR", expenses: [{ key: "expense:4", name: "Food", amounts: ["-30"], total: "-30" }], income: ["0"], saved: ["230"], invested: ["-200"], first: 0 },
      ],
    },
    {
      name: "each currency on its own, by code",
      periods: [{ totals: [total(4, "expense", "10", "USD"), total(4, "expense", "20")], flows: [] }],
      want: [
        { currencyCode: "EUR", expenses: [{ key: "expense:4", name: "Food", amounts: ["20"], total: "20" }], income: ["0"], saved: ["-20"], invested: ["0"], first: 0 },
        { currencyCode: "USD", expenses: [{ key: "expense:4", name: "Food", amounts: ["10"], total: "10" }], income: ["0"], saved: ["-10"], invested: ["0"], first: 0 },
      ],
    },
    { name: "nothing at all", periods: [empty, empty], want: [] },
  ]
  for (const { name, periods, leaves, want } of cases) {
    it(name, () => expect(currencySeries(periods, categories, { leaves })).toEqual(want))
  }
})

describe("monthlyStats", () => {
  const cases: { name: string; amounts: string[]; want: ReturnType<typeof monthlyStats> }[] = [
    { name: "an odd count", amounts: ["300", "100", "-50"], want: { mean: "116.67", median: "100" } },
    { name: "an even count averages the middle two", amounts: ["10", "40", "20", "1000"], want: { mean: "267.5", median: "30" } },
    { name: "no months", amounts: [], want: undefined },
  ]
  for (const { name, amounts, want } of cases) {
    it(name, () => expect(monthlyStats(amounts, 2)).toEqual(want))
  }
})

describe("shadeOf", () => {
  const cases: { name: string; amount: string; max: string; want: number }[] = [
    { name: "the largest is the darkest", amount: "500", max: "500", want: 5 },
    { name: "a sliver still shows", amount: "0.01", max: "500", want: 1 },
    { name: "the middle", amount: "250", max: "500", want: 3 },
    { name: "nothing", amount: "0", max: "500", want: 0 },
    { name: "a refund", amount: "-20", max: "500", want: 0 },
    { name: "no scale", amount: "10", max: "0", want: 0 },
  ]
  for (const { name, amount, max, want } of cases) {
    it(name, () => expect(shadeOf(amount, max)).toBe(want))
  }
})

describe("maxOf", () => {
  it("is the largest, or zero", () => {
    expect(maxOf(["3", "12.5", "-40"])).toBe("12.5")
    expect(maxOf(["-1"])).toBe("0")
  })
})

describe("savingsRates", () => {
  const series = (income: string[], saved: string[], invested: string[]): CurrencySeries => ({
    currencyCode: "EUR",
    expenses: [],
    income,
    saved,
    invested,
    first: 0,
  })
  const cases: { name: string; series: CurrencySeries; want: (string | undefined)[] }[] = [
    {
      name: "saved plus invested over income, nothing without income",
      series: series(["3000", "3000", "0", "1000"], ["1100", "2250", "-500", "-200"], ["500", "0", "0", "0"]),
      want: ["53.33", "75", undefined, "0"],
    },
    {
      name: "a month spending more than it earned saved nothing of its income",
      series: series(["1000", "2000"], ["-300", "100"], ["0", "0"]),
      want: ["0", "5"],
    },
    { name: "no months", series: series([], [], []), want: [] },
  ]
  for (const { name, series, want } of cases) {
    it(name, () => expect(savingsRates(series)).toEqual(want))
  }
})

describe("cumulativeNet", () => {
  const series = (saved: string[], invested: string[]): CurrencySeries => ({
    currencyCode: "EUR",
    expenses: [],
    income: saved.map(() => "0"),
    saved,
    invested,
    first: 0,
  })
  const cases: { name: string; series: CurrencySeries; want: string[] }[] = [
    {
      name: "the running total, drawing on savings counts negative",
      series: series(["1100", "2250", "-500"], ["500", "0", "0"]),
      want: ["1600", "3850", "3350"],
    },
    {
      name: "selling investments adds back",
      series: series(["-300", "100"], ["0", "-200"]),
      want: ["-300", "-400"],
    },
    { name: "no months", series: series([], []), want: [] },
  ]
  for (const { name, series, want } of cases) {
    it(name, () => expect(cumulativeNet(series)).toEqual(want))
  }
})
