import type { Category, CategoryTotal, CurrencyFlows } from "@/api"

import { cashflows, netFlow } from "./cashflow"
import { addDecimals, compareDecimals, divideDecimals, percentOf } from "./decimal"
import { addMonths, monthOf, monthRange, periodTotals, type Month } from "./period-totals"

// seriesMonths is the count months up to last, oldest first.
export function seriesMonths(last: Month, count: number): Month[] {
  return Array.from({ length: count }, (_, n) => addMonths(last, n - count + 1))
}

// seriesBounds is the instants between months, from the start of the first
// to the end of the last, in the browser's time zone, as the series endpoint
// takes them.
export function seriesBounds(months: Month[]): string[] {
  return [...months.map((month) => monthRange(month).from), ...months.slice(-1).map((month) => monthRange(month).to)]
}

// monthsOf are the months a series' periods start in, oldest first, in the
// browser's time zone. The months a view shows come from the data when it is
// here, so they always line up with its per-month arrays even while
// placeholder data of another window is on screen.
export function monthsOf(periods: { from: string }[]): Month[] {
  return periods.map((period) => monthOf(new Date(period.from)))
}

// ExpenseRow is what a category cost each month, "0" when nothing, negative
// when refunds came to more than was spent.
export type ExpenseRow = { key: string; name: string; amounts: string[]; total: string }

// CurrencySeries is one currency's months, each array holding one entry per
// month.
export type CurrencySeries = {
  currencyCode: string
  // expenses lists the expense rows, the largest total first.
  expenses: ExpenseRow[]
  // income is what came in each month, so rates against it can be told.
  income: string[]
  // saved is what was left over, as the Sankey's "Saved" node, negative when
  // savings were drawn on.
  saved: string[]
  // invested is what went into investments, negative when more came out.
  invested: string[]
  // first is the index of the first month with any money moving in the
  // currency, so the months before it, when it was not used yet, can be
  // left out of averages.
  first: number
}

// PeriodData is a month's category totals and flows, as the series endpoint
// reports them.
export type PeriodData = { totals: CategoryTotal[]; flows: CurrencyFlows[] }

// currencySeries lines up each currency's expenses, savings and investments
// month by month, sorted by currency code. Savings and investments balance
// the same way as in the Sankey, so its month matches.
export function currencySeries(periods: PeriodData[], categories: Category[], { leaves = false } = {}): CurrencySeries[] {
  const months = periods.map(({ totals, flows }) => {
    const rows = periodTotals(totals, categories, { leaves })
    return { rows, cashflows: cashflows(rows, flows) }
  })
  const codes = [...new Set(months.flatMap((month) => month.cashflows.map((c) => c.currencyCode)))].sort((a, b) =>
    a.localeCompare(b),
  )

  return codes.map((currencyCode) => {
    const rows = new Map<string, ExpenseRow>()
    const income: string[] = []
    const saved: string[] = []
    const invested: string[] = []
    let first = -1

    months.forEach((month, n) => {
      const cashflow = month.cashflows.find((c) => c.currencyCode === currencyCode)
      income.push(month.rows.find((p) => p.currencyCode === currencyCode)?.income ?? "0")
      const nodes = [...(cashflow?.sources ?? []), ...(cashflow?.targets ?? [])]
      saved.push(netFlow(nodes, "saved", "fromSavings"))
      invested.push(netFlow(nodes, "invested", "fromInvestments"))
      if (first === -1 && cashflow && cashflow.total !== "0") {
        first = n
      }
    })

    // The rows come from the totals rather than the Sankey's nodes, which
    // move a refunded expense to the other side.
    months.forEach((month, n) => {
      const period = month.rows.find((p) => p.currencyCode === currencyCode)
      for (const row of period?.rows ?? []) {
        if (row.kind !== "expense") continue
        const key = `${row.kind}:${row.id ?? ""}`
        const expense = rows.get(key) ?? { key, name: row.name, amounts: periods.map(() => "0"), total: "0" }
        expense.amounts[n] = row.total
        expense.total = addDecimals(expense.total, row.total)
        rows.set(key, expense)
      }
    })

    return {
      currencyCode,
      expenses: [...rows.values()].sort((a, b) => compareDecimals(b.total, a.total)),
      income,
      saved,
      invested,
      first: first === -1 ? periods.length : first,
    }
  })
}

// MonthlyStats is the mean and the median of a run of monthly amounts.
export type MonthlyStats = { mean: string; median: string }

// monthlyStats is the mean and median of amounts, rounded to places, or
// nothing without amounts.
export function monthlyStats(amounts: string[], places: number): MonthlyStats | undefined {
  if (amounts.length === 0) {
    return undefined
  }
  const sum = amounts.reduce((total, amount) => addDecimals(total, amount), "0")
  const sorted = [...amounts].sort(compareDecimals)
  const middle = Math.floor(sorted.length / 2)
  const median =
    sorted.length % 2 === 1 ? sorted[middle] : divideDecimals(addDecimals(sorted[middle - 1], sorted[middle]), "2", places)
  return { mean: divideDecimals(sum, String(amounts.length), places), median }
}

// savingsRates is each month's saved plus invested as a percentage of its
// income, rounded to places, floored at zero, or undefined for a month
// without income. A month that drew on savings kept nothing of its income,
// so its rate is 0, not negative; the drawdown shows in cumulativeNet.
export function savingsRates(series: CurrencySeries, places = 2): (string | undefined)[] {
  return series.income.map((income, n) => {
    const rate = percentOf(addDecimals(series.saved[n], series.invested[n]), income, places)
    return rate !== undefined && compareDecimals(rate, "0") < 0 ? "0" : rate
  })
}

// cumulativeNet is the running total of what each month generated, saved plus
// invested, so a month drawing on savings or selling investments counts
// negative.
export function cumulativeNet(series: CurrencySeries): string[] {
  let total = "0"
  return series.saved.map((saved, n) => {
    total = addDecimals(total, addDecimals(saved, series.invested[n]))
    return total
  })
}

// shadeSteps is how many shades a heatmap tells apart; more would be hard
// to read off a cell.
export const shadeSteps = 5

// shadeOf is the shade of amount on a scale up to max, from 1 to
// shadeSteps, or 0 when nothing was spent, or refunds outweighed spending.
export function shadeOf(amount: string, max: string): number {
  if (compareDecimals(amount, "0") <= 0 || compareDecimals(max, "0") <= 0) {
    return 0
  }
  return Math.min(shadeSteps, Math.max(1, Math.ceil((Number(amount) / Number(max)) * shadeSteps)))
}

// maxOf is the largest of amounts, "0" when none is positive.
export function maxOf(amounts: string[]): string {
  return amounts.reduce((max, amount) => (compareDecimals(amount, max) > 0 ? amount : max), "0")
}
