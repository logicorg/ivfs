import { keepPreviousData, useQuery } from "@tanstack/react-query"
import { ChevronLeft, ChevronRight } from "lucide-react"
import { useState } from "react"

import type { Category } from "@/api"
import { getCashflowSeriesOptions } from "@/api/@tanstack/react-query.gen"
import { ProblemMessages } from "@/components/form-fields"
import { useFormatAmount } from "@/components/privacy-provider"
import { TrendCharts } from "@/components/cashflow-trend-charts"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import {
  currencySeries,
  maxOf,
  monthlyStats,
  monthsOf,
  seriesBounds,
  seriesMonths,
  shadeOf,
  shadeSteps,
  type CurrencySeries,
} from "@/lib/cashflow-series"
import { addDecimals } from "@/lib/decimal"
import { addMonths, formatMonth, monthRange, type Month } from "@/lib/period-totals"

// trendSpans are how many months the section can show, oldest first; the
// series endpoint takes at most 36 periods, so no more than 3 years.
const trendSpans = [
  { months: 6, label: "6M" },
  { months: 12, label: "1Y" },
  { months: 24, label: "2Y" },
  { months: 36, label: "3Y" },
] as const

type CashflowTrendsProps = {
  last: Month
  onLastChange: (next: Month) => void
  span: number
  onSpanChange: (next: number) => void
  categories: Category[]
  leaves: boolean
  precisions: Map<string, number>
}

// CashflowTrends shows, for each currency, what came in and went out month by
// month, what each expense category cost, and what was saved and invested in
// a typical month.
export function CashflowTrends({ last, onLastChange, span, onSpanChange, categories, leaves, precisions }: CashflowTrendsProps) {
  const requested = seriesMonths(last, span)
  // The last window stays on screen while the shifted one loads, so the page
  // keeps its height.
  const series = useQuery({ ...getCashflowSeriesOptions({ query: { bounds: seriesBounds(requested) } }), placeholderData: keepPreviousData })
  // The months shown come from the data when it is here, so they always line
  // up with its per-month arrays: placeholder data can be a window of another
  // length while the new one loads.
  const months = series.data ? monthsOf(series.data.periods) : requested
  const currencies = series.data ? currencySeries(series.data.periods, categories, { leaves }) : []
  // A month still running would drag the averages down, so they stop at the
  // last one that has ended.
  const ended = months.filter((month) => new Date(monthRange(month).to) <= new Date()).length

  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <h2 className="text-xl font-semibold">Trends</h2>
        <div className="flex flex-wrap items-end gap-4">
          <div className="flex flex-col gap-2">
            <Label htmlFor="cashflow-trend-span">Window</Label>
            <Select value={String(span)} onValueChange={(value) => onSpanChange(Number(value))}>
              <SelectTrigger id="cashflow-trend-span" className="w-24">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {trendSpans.map(({ months, label }) => (
                  <SelectItem key={months} value={String(months)}>
                    {label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="flex flex-col gap-2">
            <Label>Months</Label>
            <div className="flex items-center gap-1">
              <Button variant="ghost" size="icon" aria-label="Months: earlier" onClick={() => onLastChange(addMonths(last, -1))}>
                <ChevronLeft />
              </Button>
              <span className="min-w-48 text-center tabular-nums">
                {formatMonth(months[0])} – {formatMonth(last)}
              </span>
              <Button variant="ghost" size="icon" aria-label="Months: later" onClick={() => onLastChange(addMonths(last, 1))}>
                <ChevronRight />
              </Button>
            </div>
          </div>
        </div>
      </div>
      {series.error ? (
        <ProblemMessages error={series.error} />
      ) : series.isPending ? (
        <p className="text-muted-foreground">Loading…</p>
      ) : currencies.length === 0 ? (
        <p className="text-muted-foreground">
          No money moved from {formatMonth(months[0])} to {formatMonth(last)}.
        </p>
      ) : (
        currencies.map((currency) => (
          <TrendCard
            key={currency.currencyCode}
            currency={currency}
            months={months}
            ended={ended}
            precision={precisions.get(currency.currencyCode)}
          />
        ))
      )}
    </section>
  )
}

type TrendCardProps = { currency: CurrencySeries; months: Month[]; ended: number; precision?: number }

function TrendCard({ currency, months, ended, precision }: TrendCardProps) {
  const formatAmount = useFormatAmount()
  const format = (amount: string) => formatAmount(amount, currency.currencyCode, precision)
  const [view, setView] = useState<"heatmap" | "table">("heatmap")
  const [scale, setScale] = useState<"row" | "all">("row")
  // Averages start at the first month the currency was used, so the months
  // before it do not count as months nothing was kept.
  const counted = Math.max(0, ended - currency.first)
  const places = precision ?? 2
  const kept = currency.saved.map((saved, n) => addDecimals(saved, currency.invested[n]))
  const stats = [
    { name: "Saved", amounts: currency.saved },
    { name: "Invested", amounts: currency.invested },
    { name: "Saved and invested", amounts: kept },
  ].map(({ name, amounts }) => ({ name, stats: monthlyStats(amounts.slice(currency.first, ended), places) }))

  return (
    <Card>
      <CardHeader>
        <CardTitle>{currency.currencyCode}</CardTitle>
        <CardDescription>
          {counted > 0
            ? `Per month over the ${counted} ended month${counted === 1 ? "" : "s"} since money first moved in ${currency.currencyCode}`
            : "No month has ended yet, so there is no average"}
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-6">
        {counted > 0 && (
          <div className="grid gap-3 sm:grid-cols-3">
            {stats.map(({ name, stats }) => (
              <div key={name} className="rounded-lg border p-3">
                <p className="text-sm text-muted-foreground">{name}</p>
                <p className="text-xl font-semibold tabular-nums">{stats && format(stats.mean)}</p>
                <p className="text-sm text-muted-foreground tabular-nums">mean · median {stats && format(stats.median)}</p>
              </div>
            ))}
          </div>
        )}

        <TrendCharts currency={currency} months={months} precision={precision} />

        <div className="flex flex-wrap items-center justify-between gap-2">
          <h3 className="font-medium">Expenses by month</h3>
          <div className="flex gap-2">
            {view === "heatmap" && (
              <Button variant="outline" size="sm" onClick={() => setScale(scale === "row" ? "all" : "row")}>
                {scale === "row" ? "Shade across categories" : "Shade each category on its own"}
              </Button>
            )}
            <Button variant="outline" size="sm" onClick={() => setView(view === "heatmap" ? "table" : "heatmap")}>
              {view === "heatmap" ? "Show as table" : "Show as heatmap"}
            </Button>
          </div>
        </div>
        {currency.expenses.length === 0 ? (
          <p className="text-muted-foreground">Nothing was spent in {currency.currencyCode}.</p>
        ) : view === "heatmap" ? (
          <ExpenseHeatmap currency={currency} months={months} scale={scale} format={format} />
        ) : (
          <ExpenseTable
            currency={currency}
            months={months}
            mean={(amounts) => monthlyStats(amounts.slice(currency.first, ended), places)?.mean}
            format={format}
          />
        )}
      </CardContent>
    </Card>
  )
}

const shortMonth = (month: Month) => new Intl.DateTimeFormat(undefined, { month: "short" }).format(new Date(monthRange(month).from))

// shadeColor mixes the expense hue into the card, so the lightest shade sits
// close to the surface in either theme and the darkest is the hue itself.
const shadeColor = (shade: number) =>
  shade === 0 ? undefined : `color-mix(in oklab, var(--viz-flow-out) ${Math.round((shade / shadeSteps) * 100)}%, var(--card))`

type ExpenseHeatmapProps = {
  currency: CurrencySeries
  months: Month[]
  scale: "row" | "all"
  format: (amount: string) => string
}

function ExpenseHeatmap({ currency, months, scale, format }: ExpenseHeatmapProps) {
  const overall = maxOf(currency.expenses.flatMap((row) => row.amounts))
  return (
    <div className="flex flex-col gap-3">
      <div className="overflow-x-auto">
        <div
          className="grid min-w-2xl items-center gap-0.5"
          style={{ gridTemplateColumns: `minmax(8rem, 12rem) repeat(${months.length}, minmax(2rem, 1fr))` }}
        >
          <div />
          {months.map((month, n) => (
            <div key={month} className="pb-1 text-center text-xs text-muted-foreground">
              {shortMonth(month)}
              {(n === 0 || month.endsWith("-01")) && <div>{month.slice(0, 4)}</div>}
            </div>
          ))}
          {currency.expenses.map((row) => {
            const max = scale === "row" ? maxOf(row.amounts) : overall
            return [
              <div key={row.key} className="truncate pr-2 text-sm" title={row.name}>
                {row.name}
              </div>,
              ...row.amounts.map((amount, n) => {
                const shade = shadeOf(amount, max)
                return (
                  <Tooltip key={`${row.key}@${months[n]}`}>
                    <TooltipTrigger asChild>
                      <div
                        role="img"
                        aria-label={`${row.name}, ${formatMonth(months[n])}: ${format(amount)}`}
                        className={`h-7 rounded-sm ${shade === 0 ? "bg-muted/50" : ""}`}
                        style={{ backgroundColor: shadeColor(shade) }}
                      />
                    </TooltipTrigger>
                    <TooltipContent>
                      {row.name} · {formatMonth(months[n])}: <span className="tabular-nums">{format(amount)}</span>
                    </TooltipContent>
                  </Tooltip>
                )
              }),
            ]
          })}
        </div>
      </div>
      <div className="flex items-center gap-2 text-xs text-muted-foreground">
        <span>Less</span>
        {Array.from({ length: shadeSteps }, (_, n) => (
          <span key={n} className="h-3 w-5 rounded-sm" style={{ backgroundColor: shadeColor(n + 1) }} />
        ))}
        <span>{scale === "row" ? "More, for that category" : `Up to ${format(overall)}`}</span>
        <span className="ml-2 inline-block h-3 w-5 rounded-sm bg-muted/50" />
        <span>nothing, or refunded</span>
      </div>
    </div>
  )
}

type ExpenseTableProps = {
  currency: CurrencySeries
  months: Month[]
  // mean is a row's mean over the months the averages above cover.
  mean: (amounts: string[]) => string | undefined
  format: (amount: string) => string
}

function ExpenseTable({ currency, months, mean, format }: ExpenseTableProps) {
  return (
    <div className="overflow-x-auto">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Category</TableHead>
            {months.map((month) => (
              <TableHead key={month} className="text-right">
                {shortMonth(month)} {month.slice(2, 4)}
              </TableHead>
            ))}
            <TableHead className="text-right">Mean</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {currency.expenses.map((row) => (
            <TableRow key={row.key}>
              <TableCell>{row.name}</TableCell>
              {row.amounts.map((amount, n) => (
                <TableCell key={months[n]} className="text-right tabular-nums">
                  {amount === "0" ? "" : format(amount)}
                </TableCell>
              ))}
              <TableCell className="text-right font-medium tabular-nums">
                {mean(row.amounts) && format(mean(row.amounts)!)}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}
