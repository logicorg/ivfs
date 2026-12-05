import type { CurrencyFlows } from "@/api"

import { addDecimals, compareDecimals, negate } from "./decimal"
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
// or where it went, as a positive exact decimal string.
export type CashflowNode = {
  // key tells nodes apart across periods: a category's row by its kind and
  // id, any other node by its kind.
  key: string
  kind: FlowKind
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
    const put = (node: CashflowNode, inflow: boolean) => {
      if (isPositive(node.amount)) {
        ;(inflow ? sources : targets).push(node)
      } else if (isPositive(negate(node.amount))) {
        ;(inflow ? targets : sources).push({ ...node, amount: negate(node.amount) })
      }
    }
    const putFlow = (kind: Exclude<FlowKind, "category">, amount: string) =>
      put({ key: kind, kind, name: flowNames[kind], amount }, true)

    const period = periods.find((p) => p.currencyCode === currencyCode)
    for (const row of period?.rows ?? []) {
      put({ key: `${row.kind}:${row.id ?? ""}`, kind: "category", name: row.name, amount: row.total }, row.kind === "income")
    }
    const byAmount = (a: CashflowNode, b: CashflowNode) => compareDecimals(b.amount, a.amount)
    sources.sort(byAmount)
    targets.sort(byAmount)

    const flow = flows.find((f) => f.currencyCode === currencyCode)
    if (flow) {
      putFlow("realisedGain", flow.realisedGain)
      putFlow("realisedLoss", negate(flow.realisedLoss))
      if (isPositive(flow.invested)) {
        putFlow("invested", negate(flow.invested))
      } else {
        putFlow("fromInvestments", negate(flow.invested))
      }
      putFlow("convertedIn", flow.convertedIn)
      putFlow("convertedOut", negate(flow.convertedOut))
      putFlow("borrowed", flow.borrowed)
      putFlow("repaid", negate(flow.repaid))
    }

    const sum = (nodes: CashflowNode[]) => nodes.reduce((total, node) => addDecimals(total, node.amount), "0")
    const left = addDecimals(sum(sources), negate(sum(targets)))
    if (isPositive(left)) {
      putFlow("saved", negate(left))
    } else {
      putFlow("fromSavings", negate(left))
    }
    return { currencyCode, sources, targets, total: sum(sources), gainUnknown: flow?.gainUnknown ?? false }
  })
}

// SankeyData is a currency's cashflow as a Sankey chart draws it: every
// source flows into a middle node named after the currency, which flows into
// every target. Values are numbers, which the chart needs to size the links;
// the exact amounts stay on the nodes.
export type SankeyData = {
  nodes: (CashflowNode | { key: string; kind: "currency"; name: string; amount: string })[]
  links: { source: number; target: number; value: number }[]
}

// sankeyData lays out a currency's cashflow for a Sankey chart: the sources,
// then the middle node, then the targets.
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
