import { describe, expect, it } from "vitest"

import type { CurrencyFlows } from "@/api"

import { cashflows, periodSummary, sankeyData, type CashflowNode, type CurrencyCashflow, type PeriodSummary } from "./cashflow"
import type { CurrencyPeriod, PeriodRow } from "./period-totals"

// period is a currency's category rows; the totals cashflows does not read
// are left at zero.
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

const vest: PeriodRow = { id: 1, name: "Vests", kind: "income", total: "1000" }
const tax: PeriodRow = { id: 2, name: "Tax", kind: "expense", total: "400" }
const salary: PeriodRow = { id: 3, name: "Salary", kind: "income", total: "2000" }
const groceries: PeriodRow = { id: 4, name: "Groceries", kind: "expense", total: "300" }
const fees: PeriodRow = { id: 5, name: "Fees", kind: "expense", total: "2" }

const node = (kind: CashflowNode["kind"], name: string, amount: string, key: string = kind): CashflowNode => ({
  key,
  kind,
  name,
  amount,
})
const category = ({ id, kind, name }: PeriodRow, amount: string) => node("category", name, amount, `${kind}:${id ?? ""}`)

describe("cashflows", () => {
  const cases: { name: string; periods: CurrencyPeriod[]; flows: CurrencyFlows[]; want: CurrencyCashflow[] }[] = [
    { name: "nothing", periods: [], flows: [], want: [] },
    {
      name: "a vest sold at its value saves what the tax left",
      periods: [period("EUR", vest, tax)],
      flows: [],
      want: [
        {
          currencyCode: "EUR",
          sources: [category(vest, "1000")],
          targets: [category(tax, "400"), node("saved", "Saved", "600")],
          total: "1000",
          gainUnknown: false,
        },
      ],
    },
    {
      name: "a vest sold above its value adds the gain",
      periods: [period("EUR", vest, tax)],
      flows: [flows("EUR", { realisedGain: "300" })],
      want: [
        {
          currencyCode: "EUR",
          sources: [category(vest, "1000"), node("realisedGain", "Realised gain", "300")],
          targets: [category(tax, "400"), node("saved", "Saved", "900")],
          total: "1300",
          gainUnknown: false,
        },
      ],
    },
    {
      name: "a vest sold below its value takes the loss",
      periods: [period("EUR", vest, tax)],
      flows: [flows("EUR", { realisedLoss: "120" })],
      want: [
        {
          currencyCode: "EUR",
          sources: [category(vest, "1000")],
          targets: [category(tax, "400"), node("realisedLoss", "Realised loss", "120"), node("saved", "Saved", "480")],
          total: "1000",
          gainUnknown: false,
        },
      ],
    },
    {
      name: "a vest not sold is invested",
      periods: [period("EUR", vest, tax)],
      flows: [flows("EUR", { invested: "600" })],
      want: [
        {
          currencyCode: "EUR",
          sources: [category(vest, "1000")],
          targets: [category(tax, "400"), node("invested", "Invested", "600")],
          total: "1000",
          gainUnknown: false,
        },
      ],
    },
    {
      name: "a sale at the average cost of the whole holding",
      periods: [period("EUR", vest, tax)],
      flows: [flows("EUR", { invested: "150", realisedGain: "150" })],
      want: [
        {
          currencyCode: "EUR",
          sources: [category(vest, "1000"), node("realisedGain", "Realised gain", "150")],
          targets: [category(tax, "400"), node("invested", "Invested", "150"), node("saved", "Saved", "600")],
          total: "1150",
          gainUnknown: false,
        },
      ],
    },
    {
      name: "a sale in the period of a vest before it comes from investments",
      periods: [],
      flows: [flows("EUR", { invested: "-600", realisedGain: "300" })],
      want: [
        {
          currencyCode: "EUR",
          sources: [node("realisedGain", "Realised gain", "300"), node("fromInvestments", "From investments", "600")],
          targets: [node("saved", "Saved", "900")],
          total: "900",
          gainUnknown: false,
        },
      ],
    },
    {
      name: "a sale with an unknown cost has no gain or loss",
      periods: [],
      flows: [flows("EUR", { invested: "-100", gainUnknown: true })],
      want: [
        {
          currencyCode: "EUR",
          sources: [node("fromInvestments", "From investments", "100")],
          targets: [node("saved", "Saved", "100")],
          total: "100",
          gainUnknown: true,
        },
      ],
    },
    {
      name: "more spent than earned comes from savings",
      periods: [period("EUR", { ...salary, total: "200" }, groceries)],
      flows: [],
      want: [
        {
          currencyCode: "EUR",
          sources: [category(salary, "200"), node("fromSavings", "From savings", "100")],
          targets: [category(groceries, "300")],
          total: "300",
          gainUnknown: false,
        },
      ],
    },
    {
      name: "negative totals go on the other side, the largest first",
      periods: [period("EUR", salary, { ...groceries, total: "-50" }, { ...vest, total: "-10" }, tax)],
      flows: [],
      want: [
        {
          currencyCode: "EUR",
          sources: [category(salary, "2000"), category(groceries, "50")],
          targets: [category(tax, "400"), category(vest, "10"), node("saved", "Saved", "1640")],
          total: "2050",
          gainUnknown: false,
        },
      ],
    },
    {
      name: "a conversion takes out of one currency and brings into the other",
      periods: [period("EUR", fees)],
      flows: [flows("USD", { convertedIn: "324.15" }), flows("EUR", { convertedOut: "300" })],
      want: [
        {
          currencyCode: "EUR",
          sources: [node("fromSavings", "From savings", "302")],
          targets: [category(fees, "2"), node("convertedOut", "Converted out", "300")],
          total: "302",
          gainUnknown: false,
        },
        {
          currencyCode: "USD",
          sources: [node("convertedIn", "Converted in", "324.15")],
          targets: [node("saved", "Saved", "324.15")],
          total: "324.15",
          gainUnknown: false,
        },
      ],
    },
    {
      name: "card purchases are borrowed and payments repay",
      periods: [period("EUR", { ...groceries, total: "45" })],
      flows: [flows("EUR", { borrowed: "45", repaid: "35" })],
      want: [
        {
          currencyCode: "EUR",
          sources: [node("borrowed", "Borrowed", "45"), node("fromSavings", "From savings", "35")],
          targets: [category(groceries, "45"), node("repaid", "Debt repaid", "35")],
          total: "80",
          gainUnknown: false,
        },
      ],
    },
    {
      name: "a currency that balances has no saved node",
      periods: [period("EUR", salary, { ...groceries, total: "2000" })],
      flows: [],
      want: [
        {
          currencyCode: "EUR",
          sources: [category(salary, "2000")],
          targets: [category(groceries, "2000")],
          total: "2000",
          gainUnknown: false,
        },
      ],
    },
  ]

  for (const { name, periods, flows, want } of cases) {
    it(name, () => {
      expect(cashflows(periods, flows)).toEqual(want)
    })
  }
})

describe("periodSummary", () => {
  const summary = (income: string, expenses: string, net: string): CurrencyPeriod => ({ currencyCode: "EUR", income, expenses, net, rows: [] })
  const cases: { name: string; period: CurrencyPeriod; cashflow?: CurrencyCashflow; want: PeriodSummary }[] = [
    {
      name: "saved plus invested over income",
      period: summary("3000", "1400", "1600"),
      cashflow: { currencyCode: "EUR", sources: [], targets: [node("saved", "Saved", "1100"), node("invested", "Invested", "500")], total: "1600", gainUnknown: false },
      want: { income: "3000", expenses: "1400", net: "1600", savingsRate: "53.33" },
    },
    {
      name: "drawing on savings or selling investments floors the rate at zero",
      period: summary("200", "300", "-100"),
      cashflow: {
        currencyCode: "EUR",
        sources: [node("fromSavings", "From savings", "100"), node("fromInvestments", "From investments", "50")],
        targets: [],
        total: "150",
        gainUnknown: false,
      },
      want: { income: "200", expenses: "300", net: "-100", savingsRate: "0" },
    },
    {
      name: "without a cashflow everything left over counts as saved",
      period: summary("1000", "400", "600"),
      want: { income: "1000", expenses: "400", net: "600", savingsRate: "60" },
    },
    {
      name: "no income, no rate",
      period: summary("0", "50", "-50"),
      cashflow: { currencyCode: "EUR", sources: [node("fromSavings", "From savings", "50")], targets: [], total: "50", gainUnknown: false },
      want: { income: "0", expenses: "50", net: "-50", savingsRate: undefined },
    },
    {
      name: "a period spending more than it earned saved nothing of its income",
      period: summary("1000", "1400", "-400"),
      want: { income: "1000", expenses: "1400", net: "-400", savingsRate: "0" },
    },
  ]

  for (const { name, period, cashflow, want } of cases) {
    it(name, () => {
      expect(periodSummary(period, cashflow)).toEqual(want)
    })
  }
})

describe("sankeyData", () => {
  it("links every source to the currency and the currency to every target", () => {
    const [cashflow] = cashflows([period("EUR", salary, groceries)], [flows("EUR", { invested: "500.5" })])
    expect(sankeyData(cashflow)).toEqual({
      nodes: [
        category(salary, "2000"),
        { key: "currency", kind: "currency", name: "EUR", amount: "2000" },
        category(groceries, "300"),
        node("invested", "Invested", "500.5"),
        node("saved", "Saved", "1199.5"),
      ],
      links: [
        { source: 0, target: 1, value: 2000 },
        { source: 1, target: 2, value: 300 },
        { source: 1, target: 3, value: 500.5 },
        { source: 1, target: 4, value: 1199.5 },
      ],
    })
  })
})
