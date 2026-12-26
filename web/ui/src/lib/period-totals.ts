import type { Category, CategoryTotal } from "@/api"

import { addDecimals, compareDecimals, negate } from "./decimal"

// A PeriodRow is a category's total, by default a top-level one's with the
// totals of every category under it rolled up into it, or, without an id, the
// total of what has no category.
export type PeriodRow = { id?: number; name: string; kind: Category["kind"]; total: string }

// uncategorizedName names the row of what has no category.
export const uncategorizedName = "Uncategorized"

// CurrencyPeriod is what was earned and spent in one currency over a period,
// and the difference, as exact decimal strings.
export type CurrencyPeriod = {
  currencyCode: string
  income: string
  expenses: string
  net: string
  // rows lists income before expenses, the largest total first in each.
  rows: PeriodRow[]
}

// periodTotals sums each category's total into its top-level category, or,
// with leaves, keeps each category's own total in a row of its own, and sums
// those by currency, sorted by code. A category whose parent is not listed is
// its own top level, and one that is not listed at all is shown by its id.
// What has no category is a row of its own in each kind.
export function periodTotals(totals: CategoryTotal[], categories: Category[], { leaves = false } = {}): CurrencyPeriod[] {
  const byID = new Map(categories.map((category) => [category.id, category]))
  const topLevel = (id: number | undefined): { id?: number; name: string } => {
    if (id === undefined) {
      return { name: uncategorizedName }
    }
    let category = byID.get(id)
    if (!category) {
      return { id, name: `Category ${id}` }
    }
    if (leaves) {
      return category
    }
    for (let parent = byID.get(category.parentId ?? -1); parent; parent = byID.get(parent.parentId ?? -1)) {
      category = parent
    }
    return category
  }

  const periods = new Map<string, Map<string, PeriodRow>>()
  for (const { categoryId, kind, currencyCode, total } of totals) {
    const rows = periods.get(currencyCode) ?? new Map<string, PeriodRow>()
    const root = topLevel(categoryId)
    // The kind is part of the key for the rows without a category, one of
    // each kind.
    const key = `${kind}:${root.id ?? ""}`
    const row = rows.get(key) ?? { id: root.id, name: root.name, kind, total: "0" }
    row.total = addDecimals(row.total, total)
    rows.set(key, row)
    periods.set(currencyCode, rows)
  }

  return [...periods.entries()]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([currencyCode, byRoot]) => {
      const rows = [...byRoot.values()].sort(
        (a, b) => (a.kind === b.kind ? 0 : a.kind === "income" ? -1 : 1) || compareDecimals(b.total, a.total),
      )
      const sum = (kind: Category["kind"]) =>
        rows.filter((row) => row.kind === kind).reduce((total, row) => addDecimals(total, row.total), "0")
      const income = sum("income")
      const expenses = sum("expense")
      return { currencyCode, income, expenses, net: addDecimals(income, negate(expenses)), rows }
    })
}

// A Granularity is how long a period is.
export type Granularity = "month" | "quarter" | "year"

// A Month is a calendar month, such as "2026-01".
export type Month = `${number}-${string}`

// A Period is a calendar month, quarter or year, such as "2026-01", "2026-Q1"
// or "2026".
export type Period = Month | `${number}-Q${1 | 2 | 3 | 4}` | `${number}`

// A Span is a period as its first month, counted from 0 in its year, and its
// number of months.
type Span = { year: number; first: number; months: number }

const monthPattern = /^(\d{4})-(0[1-9]|1[0-2])$/
const quarterPattern = /^(\d{4})-Q([1-4])$/
const yearPattern = /^(\d{4})$/

function spanOf(period: string): Span | undefined {
  let match = monthPattern.exec(period)
  if (match) {
    return { year: Number(match[1]), first: Number(match[2]) - 1, months: 1 }
  }
  match = quarterPattern.exec(period)
  if (match) {
    return { year: Number(match[1]), first: (Number(match[2]) - 1) * 3, months: 3 }
  }
  match = yearPattern.exec(period)
  return match ? { year: Number(match[1]), first: 0, months: 12 } : undefined
}

function granularityOfSpan({ months }: Span): Granularity {
  return months === 1 ? "month" : months === 3 ? "quarter" : "year"
}

// granularityOf is how long period is, or undefined when it is not one.
export function granularityOf(period: unknown): Granularity | undefined {
  const span = typeof period === "string" ? spanOf(period) : undefined
  return span && granularityOfSpan(span)
}

// periodOf is the period of granularity date falls in, in the browser's time
// zone.
export function periodOf(date: Date, granularity: Granularity): Period {
  const year = date.getFullYear()
  switch (granularity) {
    case "month":
      return `${year}-${String(date.getMonth() + 1).padStart(2, "0")}`
    case "quarter":
      return `${year}-Q${(Math.floor(date.getMonth() / 3) + 1) as 1 | 2 | 3 | 4}`
    case "year":
      return `${year}`
  }
}

// isPeriod is whether text is a month, quarter or year, such as "2026-01",
// "2026-Q1" or "2026".
export function isPeriod(text: unknown): text is Period {
  return granularityOf(text) !== undefined
}

// addPeriods is period moved by count periods of its granularity, back when
// count is negative.
export function addPeriods(period: Period, count: number): Period {
  const span = mustSpan(period)
  return periodOf(new Date(span.year, span.first + count * span.months, 1), granularityOfSpan(span))
}

// samePeriodLastYear is the period a year before, of the same granularity:
// "2026-03" becomes "2025-03", "2026-Q2" becomes "2025-Q2", "2026" becomes
// "2025".
export function samePeriodLastYear(period: Period): Period {
  const span = mustSpan(period)
  return addPeriods(period, span.months === 1 ? -12 : span.months === 3 ? -4 : -1)
}

// periodRange is the half-open range a period covers, from the start of its
// first day to the start of the next period's, in the browser's time zone.
export function periodRange(period: Period): { from: string; to: string } {
  const { year, first, months } = mustSpan(period)
  return { from: new Date(year, first, 1).toISOString(), to: new Date(year, first + months, 1).toISOString() }
}

// formatPeriod shows a period, such as "January 2026", "Q1 2026" or "2026",
// in the reader's locale unless one is given.
export function formatPeriod(period: Period, locale?: string): string {
  const span = mustSpan(period)
  switch (granularityOfSpan(span)) {
    case "month":
      return new Intl.DateTimeFormat(locale, { month: "long", year: "numeric" }).format(new Date(span.year, span.first, 1))
    case "quarter":
      return `Q${span.first / 3 + 1} ${span.year}`
    case "year":
      return String(span.year)
  }
}

function mustSpan(period: Period): Span {
  const span = spanOf(period)
  if (!span) {
    throw new Error(`"${period}" is not a month, quarter or year, such as 2026-01, 2026-Q1 or 2026`)
  }
  return span
}

// monthOf is the month date falls in, in the browser's time zone.
export function monthOf(date: Date): Month {
  return periodOf(date, "month") as Month
}

// isMonth is whether text is a month such as "2026-01".
export function isMonth(text: unknown): text is Month {
  return granularityOf(text) === "month"
}

// addMonths is month moved by count months, back when count is negative.
export function addMonths(month: Month, count: number): Month {
  return addPeriods(month, count) as Month
}

// monthRange is the period a month covers, from the start of its first day
// to the start of the next month's, in the browser's time zone.
export function monthRange(month: Month): { from: string; to: string } {
  return periodRange(month)
}

// formatMonth shows a month, such as "January 2026", in the reader's locale
// unless one is given.
export function formatMonth(month: Month, locale?: string): string {
  return formatPeriod(month, locale)
}
