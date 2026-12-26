import { describe, expect, it } from "vitest"

import type { Category, CategoryTotal } from "@/api"

import {
  addMonths,
  addPeriods,
  formatMonth,
  formatPeriod,
  granularityOf,
  isMonth,
  monthOf,
  monthRange,
  periodOf,
  periodRange,
  periodTotals,
  samePeriodLastYear,
  type CurrencyPeriod,
  type Granularity,
  type Month,
  type Period,
} from "./period-totals"

const category = (id: number, name: string, fields: Partial<Category> = {}): Category => ({
  id,
  name,
  kind: "expense",
  closed: false,
  ...fields,
})

const food = category(1, "Food")
const groceries = category(2, "Groceries", { parentId: 1 })
const bakery = category(3, "Bakery", { parentId: 2 })
const travel = category(4, "Travel")
const salary = category(5, "Salary", { kind: "income" })
const gifts = category(6, "Gifts", { kind: "income" })
const categories = [food, groceries, bakery, travel, salary, gifts]

// total is what a category took in a currency, the euro unless dollars is set.
const total = ({ id, kind }: Category, amount: string, dollars = false): CategoryTotal => ({
  categoryId: id,
  kind,
  currencyId: dollars ? 2 : 1,
  currencyCode: dollars ? "USD" : "EUR",
  total: amount,
})

describe("periodTotals", () => {
  const cases: { name: string; totals: CategoryTotal[]; categories: Category[]; leaves?: boolean; want: CurrencyPeriod[] }[] = [
    { name: "no totals", totals: [], categories, want: [] },
    {
      name: "subcategories rolled up into their top-level category",
      totals: [total(food, "10"), total(groceries, "20.5"), total(bakery, "4.5")],
      categories,
      want: [
        {
          currencyCode: "EUR",
          income: "0",
          expenses: "35",
          net: "-35",
          rows: [{ id: 1, name: "Food", kind: "expense", total: "35" }],
        },
      ],
    },
    {
      name: "with leaves, each category keeps its own total",
      totals: [total(food, "10"), total(groceries, "20.5"), total(bakery, "4.5")],
      categories,
      leaves: true,
      want: [
        {
          currencyCode: "EUR",
          income: "0",
          expenses: "35",
          net: "-35",
          rows: [
            { id: 2, name: "Groceries", kind: "expense", total: "20.5" },
            { id: 1, name: "Food", kind: "expense", total: "10" },
            { id: 3, name: "Bakery", kind: "expense", total: "4.5" },
          ],
        },
      ],
    },
    {
      name: "with leaves, an unlisted category is shown by its id",
      totals: [total(category(9, "Gone"), "3")],
      categories,
      leaves: true,
      want: [
        {
          currencyCode: "EUR",
          income: "0",
          expenses: "3",
          net: "-3",
          rows: [{ id: 9, name: "Category 9", kind: "expense", total: "3" }],
        },
      ],
    },
    {
      name: "income first, then expenses, the largest first in each",
      totals: [total(travel, "100"), total(gifts, "50"), total(groceries, "300"), total(salary, "2000")],
      categories,
      want: [
        {
          currencyCode: "EUR",
          income: "2050",
          expenses: "400",
          net: "1650",
          rows: [
            { id: 5, name: "Salary", kind: "income", total: "2000" },
            { id: 6, name: "Gifts", kind: "income", total: "50" },
            { id: 1, name: "Food", kind: "expense", total: "300" },
            { id: 4, name: "Travel", kind: "expense", total: "100" },
          ],
        },
      ],
    },
    {
      name: "a refund lowering the expenses",
      totals: [total(travel, "100"), total(food, "-20")],
      categories,
      want: [
        {
          currencyCode: "EUR",
          income: "0",
          expenses: "80",
          net: "-80",
          rows: [
            { id: 4, name: "Travel", kind: "expense", total: "100" },
            { id: 1, name: "Food", kind: "expense", total: "-20" },
          ],
        },
      ],
    },
    {
      name: "a category's currencies kept apart, sorted by code",
      totals: [total(travel, "30", true), total(travel, "10")],
      categories,
      want: [
        { currencyCode: "EUR", income: "0", expenses: "10", net: "-10", rows: [{ id: 4, name: "Travel", kind: "expense", total: "10" }] },
        { currencyCode: "USD", income: "0", expenses: "30", net: "-30", rows: [{ id: 4, name: "Travel", kind: "expense", total: "30" }] },
      ],
    },
    {
      name: "what has no category as a row of its own in each kind",
      totals: [
        total(travel, "10"),
        { kind: "expense", currencyId: 1, currencyCode: "EUR", total: "15" },
        { kind: "income", currencyId: 1, currencyCode: "EUR", total: "7" },
      ],
      categories,
      want: [
        {
          currencyCode: "EUR",
          income: "7",
          expenses: "25",
          net: "-18",
          rows: [
            { id: undefined, name: "Uncategorized", kind: "income", total: "7" },
            { id: undefined, name: "Uncategorized", kind: "expense", total: "15" },
            { id: 4, name: "Travel", kind: "expense", total: "10" },
          ],
        },
      ],
    },
    {
      name: "a category whose parent is not listed is its own top level",
      totals: [total(bakery, "4.5")],
      categories: [bakery],
      want: [
        { currencyCode: "EUR", income: "0", expenses: "4.5", net: "-4.5", rows: [{ id: 3, name: "Bakery", kind: "expense", total: "4.5" }] },
      ],
    },
    {
      name: "a category not listed at all shown by its id",
      totals: [total(travel, "10")],
      categories: [],
      want: [
        { currencyCode: "EUR", income: "0", expenses: "10", net: "-10", rows: [{ id: 4, name: "Category 4", kind: "expense", total: "10" }] },
      ],
    },
  ]

  for (const { name, totals, categories, leaves, want } of cases) {
    it(name, () => {
      expect(periodTotals(totals, categories, { leaves })).toEqual(want)
    })
  }
})

describe("months", () => {
  it("monthOf is the month of a date in the browser's time zone", () => {
    expect(monthOf(new Date(2026, 0, 31, 23, 59))).toBe("2026-01")
  })

  const isMonthCases: { text: unknown; want: boolean }[] = [
    { text: "2026-01", want: true },
    { text: "2026-12", want: true },
    { text: "2026-13", want: false },
    { text: "2026-1", want: false },
    { text: 202601, want: false },
  ]
  for (const { text, want } of isMonthCases) {
    it(`isMonth(${JSON.stringify(text)}) is ${want}`, () => {
      expect(isMonth(text)).toBe(want)
    })
  }

  const addMonthsCases: { month: Month; count: number; want: Month }[] = [
    { month: "2026-01", count: 1, want: "2026-02" },
    { month: "2026-12", count: 1, want: "2027-01" },
    { month: "2026-01", count: -1, want: "2025-12" },
  ]
  for (const { month, count, want } of addMonthsCases) {
    it(`addMonths(${month}, ${count}) is ${want}`, () => {
      expect(addMonths(month, count)).toBe(want)
    })
  }

  it("monthRange runs from the month's first day to the next month's", () => {
    expect(monthRange("2026-12")).toEqual({
      from: new Date(2026, 11, 1).toISOString(),
      to: new Date(2027, 0, 1).toISOString(),
    })
  })

  it("formatMonth names the month", () => {
    expect(formatMonth("2026-01", "en-US")).toBe("January 2026")
  })
})

describe("periods", () => {
  const granularityCases: { period: unknown; want: Granularity | undefined }[] = [
    { period: "2026-01", want: "month" },
    { period: "2026-Q4", want: "quarter" },
    { period: "2026", want: "year" },
    { period: "2026-Q5", want: undefined },
    { period: "2026-13", want: undefined },
    { period: "26", want: undefined },
    { period: 2026, want: undefined },
  ]
  for (const { period, want } of granularityCases) {
    it(`granularityOf(${JSON.stringify(period)}) is ${want}`, () => {
      expect(granularityOf(period)).toBe(want)
    })
  }

  const periodOfCases: { granularity: Granularity; want: Period }[] = [
    { granularity: "month", want: "2026-08" },
    { granularity: "quarter", want: "2026-Q3" },
    { granularity: "year", want: "2026" },
  ]
  for (const { granularity, want } of periodOfCases) {
    it(`periodOf a day in August 2026 by ${granularity} is ${want}`, () => {
      expect(periodOf(new Date(2026, 7, 31, 23, 59), granularity)).toBe(want)
    })
  }

  const addCases: { period: Period; count: number; want: Period }[] = [
    { period: "2026-Q4", count: 1, want: "2027-Q1" },
    { period: "2026-Q1", count: -1, want: "2025-Q4" },
    { period: "2026-Q2", count: 4, want: "2027-Q2" },
    { period: "2026", count: -2, want: "2024" },
  ]
  for (const { period, count, want } of addCases) {
    it(`addPeriods(${period}, ${count}) is ${want}`, () => {
      expect(addPeriods(period, count)).toBe(want)
    })
  }

  const lastYearCases: { period: Period; want: Period }[] = [
    { period: "2026-03", want: "2025-03" },
    { period: "2026-12", want: "2025-12" },
    { period: "2026-Q2", want: "2025-Q2" },
    { period: "2026", want: "2025" },
  ]
  for (const { period, want } of lastYearCases) {
    it(`samePeriodLastYear(${period}) is ${want}`, () => {
      expect(samePeriodLastYear(period)).toBe(want)
    })
  }

  const rangeCases: { period: Period; from: Date; to: Date }[] = [
    { period: "2026-02", from: new Date(2026, 1, 1), to: new Date(2026, 2, 1) },
    { period: "2026-Q4", from: new Date(2026, 9, 1), to: new Date(2027, 0, 1) },
    { period: "2026", from: new Date(2026, 0, 1), to: new Date(2027, 0, 1) },
  ]
  for (const { period, from, to } of rangeCases) {
    it(`periodRange(${period}) runs from its first day to the next period's`, () => {
      expect(periodRange(period)).toEqual({ from: from.toISOString(), to: to.toISOString() })
    })
  }

  const formatCases: { period: Period; want: string }[] = [
    { period: "2026-01", want: "January 2026" },
    { period: "2026-Q2", want: "Q2 2026" },
    { period: "2026", want: "2026" },
  ]
  for (const { period, want } of formatCases) {
    it(`formatPeriod(${period}) is ${want}`, () => {
      expect(formatPeriod(period, "en-US")).toBe(want)
    })
  }

  it("a text that is not a period is refused", () => {
    expect(() => periodRange("2026-Q5")).toThrow("not a month, quarter or year")
  })
})
