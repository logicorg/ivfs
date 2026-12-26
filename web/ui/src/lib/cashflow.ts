import type { CurrencyFlows } from "@/api"

import { addDecimals, compareDecimals, negate, percentOf } from "./decimal"
import type { CurrencyPeriod } from "./period-totals"

// A FlowKind is what a CashflowNode stands for: a category's row, or one of
// the flows besides income and expenses, or the balance that makes both sides
// equal.
export type FlowKind =
  | "category"
  | "realisedGain"
  | "realisedLoss"
  | "invested"
  | "fromInvestments"
  | "convertedIn"
  | "convertedOut"
  | "borrowed"
  | "repaid"
  | "saved"
  | "fromSavings"

// A CashflowNode is one side of a currency's cashflow: where money came from,
// or where it went, as a positive exact decimal string, or, in a Sankey chart,
// the currency in the middle.
export type CashflowNode = {
  // key tells nodes apart across periods: a category's row by its kind and
  // id, any other node by its kind.
  key: string
  kind: FlowKind | "currency"
  name: string
  amount: string
}

// CurrencyCashflow is where money came from and where it went in one currency
// over a period. Both sides sum to total.
export type CurrencyCashflow = {
  currencyCode: string
  // sources lists the categories, the largest first, then the other flows.
  sources: CashflowNode[]
  // targets lists the categories, the largest first, then the other flows.
  targets: CashflowNode[]
  total: string
  // gainUnknown is set when a sale's cost could not be told, so its gain or
  // loss is missing and it counts in the investments node at what it
  // received.
  gainUnknown: boolean
}

// flowNames names the nodes that are not categories.
export const flowNames: Record<Exclude<FlowKind, "category">, string> = {
  realisedGain: "Realised gain",
  realisedLoss: "Realised loss",
  invested: "Invested",
  fromInvestments: "From investments",
  convertedIn: "Converted in",
  convertedOut: "Converted out",
  borrowed: "Borrowed",
  repaid: "Debt repaid",
  saved: "Saved",
  fromSavings: "From savings",
}

const isPositive = (amount: string) => compareDecimals(amount, "0") > 0

// cashflows puts each currency's category rows and flows on the side money
// came from or went to, sorted by currency code. Income is a source and an
// expense a target, unless refunds made its total negative, which puts it on
// the other side. Invested is a target, or a source named "From investments"
// when negative. What is left over is "Saved", or "From savings" when more
// went out than came in, so both sides are equal. Zeros are left out.
export function cashflows(periods: CurrencyPeriod[], flows: CurrencyFlows[]): CurrencyCashflow[] {
  const codes = [...new Set([...periods.map((p) => p.currencyCode), ...flows.map((f) => f.currencyCode)])].sort((a, b) =>
    a.localeCompare(b),
  )
  return codes.map((currencyCode) => {
    const sources: CashflowNode[] = []
    const targets: CashflowNode[] = []
    // put adds node to the side it belongs on, or to the other one, as a
    // positive amount, when its amount is negative.
    const put = (node: CashflowNode, inflow: boolean) => {
      const negative = isPositive(negate(node.amount))
      if (negative || isPositive(node.amount)) {
        const side = inflow !== negative ? sources : targets
        side.push(negative ? { ...node, amount: negate(node.amount) } : node)
      }
    }
    const putFlow = (kind: Exclude<FlowKind, "category">, amount: string, inflow: boolean) =>
      put({ key: kind, kind, name: flowNames[kind], amount }, inflow)

    const period = periods.find((p) => p.currencyCode === currencyCode)
    for (const row of period?.rows ?? []) {
      put({ key: `${row.kind}:${row.id ?? ""}`, kind: "category", name: row.name, amount: row.total }, row.kind === "income")
    }
    const byAmount = (a: CashflowNode, b: CashflowNode) => compareDecimals(b.amount, a.amount)
    sources.sort(byAmount)
    targets.sort(byAmount)

    const flow = flows.find((f) => f.currencyCode === currencyCode)
    if (flow) {
      putFlow("realisedGain", flow.realisedGain, true)
      putFlow("realisedLoss", flow.realisedLoss, false)
      putFlow(isPositive(flow.invested) ? "invested" : "fromInvestments", flow.invested, false)
      putFlow("convertedIn", flow.convertedIn, true)
      putFlow("convertedOut", flow.convertedOut, false)
      putFlow("borrowed", flow.borrowed, true)
      putFlow("repaid", flow.repaid, false)
    }

    const sum = (nodes: CashflowNode[]) => nodes.reduce((total, node) => addDecimals(total, node.amount), "0")
    const left = addDecimals(sum(sources), negate(sum(targets)))
    putFlow(isPositive(left) ? "saved" : "fromSavings", left, false)
    return { currencyCode, sources, targets, total: sum(sources), gainUnknown: flow?.gainUnknown ?? false }
  })
}

// netFlow is a pair of nodes' net amount: what went out under one kind less
// what came back under the other.
export function netFlow(nodes: CashflowNode[], out: FlowKind, back: FlowKind): string {
  return addDecimals(nodes.find((node) => node.kind === out)?.amount ?? "0", negate(nodes.find((node) => node.kind === back)?.amount ?? "0"))
}

// keptOf is what a cashflow kept out of its total: what was saved plus what
// was invested, negative when savings or investments were drawn on.
export function keptOf({ sources, targets }: CurrencyCashflow): string {
  const nodes = [...sources, ...targets]
  return addDecimals(netFlow(nodes, "saved", "fromSavings"), netFlow(nodes, "invested", "fromInvestments"))
}

// PeriodSummary is one currency's period in a nutshell: what came in, what
// went out, the difference, and what share of the income was kept.
export type PeriodSummary = {
  income: string
  expenses: string
  net: string
  // savingsRate is the kept share of the income as a percentage, floored at
  // zero, or undefined when there was no income.
  savingsRate: string | undefined
}

// periodSummary sums up one currency's period. The savings rate comes from the
// cashflow's saved and invested nodes, floored at zero: a period that drew on
// savings kept nothing of its income; without a cashflow, everything left
// over counts as saved.
export function periodSummary(period: CurrencyPeriod, cashflow?: CurrencyCashflow, places = 2): PeriodSummary {
  const kept = cashflow ? keptOf(cashflow) : period.net
  const rate = percentOf(kept, period.income, places)
  return {
    income: period.income,
    expenses: period.expenses,
    net: period.net,
    savingsRate: rate !== undefined && compareDecimals(rate, "0") < 0 ? "0" : rate,
  }
}

// SankeyData is a currency's cashflow as a Sankey chart draws it: every
// source flows into a middle node named after the currency, which flows into
// every target. Values are numbers, which the chart needs to size the links;
// the exact amounts stay on the nodes.
export type SankeyData = {
  nodes: CashflowNode[]
  links: { source: number; target: number; value: number }[]
}

// sankeyData lays out a currency's cashflow for a Sankey chart: the sources,
// then the middle node, then the targets. A currency whose total is zero has
// no links, so the page should not chart it.
export function sankeyData({ currencyCode, sources, targets, total }: CurrencyCashflow): SankeyData {
  const middle = sources.length
  return {
    nodes: [...sources, { key: "currency", kind: "currency", name: currencyCode, amount: total }, ...targets],
    links: [
      ...sources.map((node, n) => ({ source: n, target: middle, value: Number(node.amount) })),
      ...targets.map((node, n) => ({ source: middle, target: middle + 1 + n, value: Number(node.amount) })),
    ],
  }
}
