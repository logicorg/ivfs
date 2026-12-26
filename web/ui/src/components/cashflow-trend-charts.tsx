import { Bar, BarChart, Line, LineChart, ReferenceLine, ResponsiveContainer, Tooltip } from "recharts"

import { ChartAxes } from "@/components/chart-axes"
import { useFormatAmount, usePrivacy } from "@/components/privacy-provider"
import { cumulativeNet, savingsRates, type CurrencySeries } from "@/lib/cashflow-series"
import { addDecimals } from "@/lib/decimal"
import { amountMask } from "@/lib/money"
import { formatMonth, type Month } from "@/lib/period-totals"

// TrendCharts draws three views of a currency over the months: income against
// expenses, the savings rate, and the running total of what was kept. Numbers
// only place the marks; every figure shown is formatted from the exact
// strings.
export function TrendCharts({ currency, months, precision }: { currency: CurrencySeries; months: Month[]; precision?: number }) {
  const formatAmount = useFormatAmount()
  const format = (amount: string) => formatAmount(amount, currency.currencyCode, precision)
  // The expense rows hold each category's amount; the month's total is their
  // sum.
  const expenses = months.map((_, n) => currency.expenses.reduce((total, row) => addDecimals(total, row.amounts[n]), "0"))
  const rates = savingsRates(currency)
  const running = cumulativeNet(currency)
  const bars = months.map((month, n) => ({
    month,
    income: Number(currency.income[n]),
    expenses: Number(expenses[n]),
    incomeExact: currency.income[n],
    expensesExact: expenses[n],
  }))
  // A month without income has no rate; null keeps the line honest instead of
  // dropping it to zero.
  const rateData = months.map((month, n) => ({ month, rate: rates[n] === undefined ? null : Number(rates[n]), exact: rates[n] }))
  const totalData = months.map((month, n) => ({ month, total: Number(running[n]), exact: running[n] }))

  return (
    <div className="grid gap-6 lg:grid-cols-2">
      <div className="flex flex-col gap-2">
        <h4 className="font-medium">Income and expenses</h4>
        <div className="h-56">
          <ResponsiveContainer width="100%" height="100%">
            <BarChart data={bars} margin={{ top: 8, right: 8, bottom: 0, left: 8 }}>
              <ChartAxes xKey="month" xTick={(month) => shortMonth(month as Month)} />
              <Tooltip content={<BarTooltip format={format} />} cursor={{ fill: "var(--muted)", fillOpacity: 0.3 }} />
              <Bar dataKey="income" name="Income" fill="var(--viz-flow-in)" isAnimationActive={false} />
              <Bar dataKey="expenses" name="Expenses" fill="var(--viz-flow-out)" isAnimationActive={false} />
            </BarChart>
          </ResponsiveContainer>
        </div>
      </div>
      <div className="flex flex-col gap-2">
        <h4 className="font-medium">Savings rate</h4>
        <div className="h-56">
          <ResponsiveContainer width="100%" height="100%">
            <LineChart data={rateData} margin={{ top: 8, right: 8, bottom: 0, left: 8 }}>
              <ChartAxes xKey="month" xTick={(month) => shortMonth(month as Month)} percent />
              <Tooltip content={<RateTooltip />} cursor={{ stroke: "var(--muted-foreground)", strokeDasharray: "3 3" }} />
              <ReferenceLine y={0} stroke="var(--border)" />
              <Line dataKey="rate" stroke="var(--viz-flow-kept)" strokeWidth={2} dot={false} connectNulls isAnimationActive={false} />
            </LineChart>
          </ResponsiveContainer>
        </div>
      </div>
      <div className="flex flex-col gap-2">
        <h4 className="font-medium">Cumulative net</h4>
        <div className="h-56">
          <ResponsiveContainer width="100%" height="100%">
            <LineChart data={totalData} margin={{ top: 8, right: 8, bottom: 0, left: 8 }}>
              <ChartAxes xKey="month" xTick={(month) => shortMonth(month as Month)} />
              <Tooltip content={<TotalTooltip format={format} />} cursor={{ stroke: "var(--muted-foreground)", strokeDasharray: "3 3" }} />
              <ReferenceLine y={0} stroke="var(--border)" />
              <Line dataKey="total" stroke="var(--viz-flow-kept)" strokeWidth={2} dot={false} isAnimationActive={false} />
            </LineChart>
          </ResponsiveContainer>
        </div>
      </div>
    </div>
  )
}

const shortMonth = (month: Month) => new Intl.DateTimeFormat(undefined, { month: "short" }).format(new Date(Number(month.slice(0, 4)), Number(month.slice(5, 7)) - 1, 1))

// BarTooltip shows a month's exact income and expenses, formatted.
function BarTooltip({
  format,
  active,
  payload,
}: {
  format: (amount: string) => string
  active?: boolean
  payload?: { payload: { month: Month; incomeExact: string; expensesExact: string } }[]
}) {
  if (!active || !payload?.length) return null
  const { month, incomeExact, expensesExact } = payload[0].payload
  return (
    <div className="rounded-md border bg-popover px-3 py-2 text-sm text-popover-foreground shadow-md">
      <p className="font-medium">{formatMonth(month)}</p>
      <dl className="grid grid-cols-[auto_auto] gap-x-4 tabular-nums">
        <dt className="text-muted-foreground">Income</dt>
        <dd className="text-right">{format(incomeExact)}</dd>
        <dt className="text-muted-foreground">Expenses</dt>
        <dd className="text-right">{format(expensesExact)}</dd>
      </dl>
    </div>
  )
}

// RateTooltip shows a month's savings rate; privacy mode masks it, since the
// mask hides which way it went.
function RateTooltip({
  active,
  payload,
}: {
  active?: boolean
  payload?: { payload: { month: Month; exact: string | undefined } }[]
}) {
  const { hidden } = usePrivacy()
  if (!active || !payload?.length) return null
  const { month, exact } = payload[0].payload
  return (
    <div className="rounded-md border bg-popover px-3 py-2 text-sm text-popover-foreground shadow-md">
      <p className="font-medium">{formatMonth(month)}</p>
      <p className="tabular-nums">{exact === undefined ? "no income" : hidden ? `${amountMask}%` : `${exact}%`}</p>
    </div>
  )
}

// TotalTooltip shows the running total at a month, formatted.
function TotalTooltip({
  format,
  active,
  payload,
}: {
  format: (amount: string) => string
  active?: boolean
  payload?: { payload: { month: Month; exact: string } }[]
}) {
  if (!active || !payload?.length) return null
  const { month, exact } = payload[0].payload
  return (
    <div className="rounded-md border bg-popover px-3 py-2 text-sm text-popover-foreground shadow-md">
      <p className="font-medium">{formatMonth(month)}</p>
      <p className="tabular-nums">{format(exact)}</p>
    </div>
  )
}
