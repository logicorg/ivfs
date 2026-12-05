import type { CurrencyFlows } from "@/api"

import { flowNames } from "./cashflow"
import { addDecimals, compareDecimals, divideDecimals, multiplyDecimals, negate } from "./decimal"
import { granularityOf, type CurrencyPeriod, type Period } from "./period-totals"

// A PeriodCashflow is what a period's breakdown is made of: its category
// totals, rolled up as the page shows them, and its flows.
export type PeriodCashflow = { period: Period; periods: CurrencyPeriod[]; flows: CurrencyFlows[] }

// A ComparisonLine is one category or flow in periods A and B, as exact
// decimal strings, with the change from A to B and that change as a
// percentage of A.
export type ComparisonLine = {
  key: string
  name: string
  group: "income" | "expense" | "flow"
  a: string
  b: string
  change: string
  // percent is rounded to one place, "Infinity" or "-Infinity" when A is zero
  // and B is not, and "NaN" when both are.
  percent: string
}

// CurrencyComparison is the lines of one currency: income, then expenses,
// each the largest in B first, then the flows.
export type CurrencyComparison = {
  currencyCode: string
  lines: ComparisonLine[]
  // gainUnknownA and gainUnknownB are set when a sale in A, or in B, had a
  // cost that could not be told, so its gain or loss is missing.
  gainUnknownA: boolean
  gainUnknownB: boolean
}

// flowLines are the flows compared, in their order. Invested is net: negative
// when more came out of investments than went in.
const flowLines = [
  "invested",
  "realisedGain",
  "realisedLoss",
  "convertedIn",
  "convertedOut",
  "borrowed",
  "repaid",
] as const satisfies (keyof CurrencyFlows & keyof typeof flowNames)[]

const isZero = (amount: string) => compareDecimals(amount, "0") === 0

// percentChange is the change from a to b as a percentage of a, rounded to
// one place. It is relative to a's size, so a rise is positive even from a
// negative a.
export function percentChange(a: string, b: string): string {
  const change = addDecimals(b, negate(a))
  if (isZero(a)) {
    const sign = compareDecimals(change, "0")
    return sign === 0 ? "NaN" : sign > 0 ? "Infinity" : "-Infinity"
  }
  const size = compareDecimals(a, "0") < 0 ? negate(a) : a
  return divideDecimals(multiplyDecimals(change, "100"), size, 1)
}

// compareCashflows lines up the categories and flows of two periods of the
// same granularity, by currency code. A currency, category or flow in only one
// of them counts as zero in the other, and one that is zero in both is left
// out. It throws when the periods differ in granularity.
export function compareCashflows(a: PeriodCashflow, b: PeriodCashflow): CurrencyComparison[] {
  if (granularityOf(a.period) !== granularityOf(b.period)) {
    throw new Error(`cannot compare ${a.period} with ${b.period}: pick two months, two quarters or two years`)
  }
  const codes = new Set([a, b].flatMap(({ periods, flows }) => [...periods, ...flows].map((x) => x.currencyCode)))
  return [...codes]
    .sort((x, y) => x.localeCompare(y))
    .map((currencyCode) => {
      const line = (key: string, name: string, group: ComparisonLine["group"], amountA: string, amountB: string) => ({
        key,
        name,
        group,
        a: amountA,
        b: amountB,
        change: addDecimals(amountB, negate(amountA)),
        percent: percentChange(amountA, amountB),
      })

      const rowsA = a.periods.find((p) => p.currencyCode === currencyCode)?.rows ?? []
      const rowsB = b.periods.find((p) => p.currencyCode === currencyCode)?.rows ?? []
      const categories = new Map<string, ComparisonLine>()
      for (const [rows, side] of [
        [rowsA, "a"],
        [rowsB, "b"],
      ] as const) {
        for (const row of rows) {
          const key = `${row.kind}:${row.id ?? ""}`
          const previous = categories.get(key)
          const amountA = side === "a" ? row.total : (previous?.a ?? "0")
          const amountB = side === "b" ? row.total : "0"
          categories.set(key, line(key, row.name, row.kind, amountA, amountB))
        }
      }
      const groupOrder = (group: ComparisonLine["group"]) => (group === "income" ? 0 : 1)
      const lines = [...categories.values()]
        .filter((l) => !isZero(l.a) || !isZero(l.b))
        .sort((x, y) => groupOrder(x.group) - groupOrder(y.group) || compareDecimals(y.b, x.b) || compareDecimals(y.a, x.a))

      const flowsA = a.flows.find((f) => f.currencyCode === currencyCode)
      const flowsB = b.flows.find((f) => f.currencyCode === currencyCode)
      for (const kind of flowLines) {
        const amountA = flowsA?.[kind] ?? "0"
        const amountB = flowsB?.[kind] ?? "0"
        if (!isZero(amountA) || !isZero(amountB)) {
          lines.push(line(kind, flowNames[kind], "flow", amountA, amountB))
        }
      }
      return {
        currencyCode,
        lines,
        gainUnknownA: flowsA?.gainUnknown ?? false,
        gainUnknownB: flowsB?.gainUnknown ?? false,
      }
    })
}
