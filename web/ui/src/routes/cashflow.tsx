import { keepPreviousData, useQuery } from "@tanstack/react-query"
import { createFileRoute } from "@tanstack/react-router"
import { ChevronLeft, ChevronRight } from "lucide-react"

import type { CategoryTotal, CurrencyFlows } from "@/api"
import { getCashflowFlowsOptions, getCategoryTotalsOptions, listCategoriesOptions, listCurrenciesOptions } from "@/api/@tanstack/react-query.gen"
import { CashflowChart } from "@/components/cashflow-chart"
import { CashflowTrends } from "@/components/cashflow-trends"
import { ProblemMessages } from "@/components/form-fields"
import { SummaryChip } from "@/components/summary-chip"
import { useFormatAmount, usePrivacy } from "@/components/privacy-provider"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { cashflows, periodSummary, type CurrencyCashflow, type PeriodSummary } from "@/lib/cashflow"
import { compareCashflows, type ComparisonLine, type CurrencyComparison } from "@/lib/cashflow-comparison"
import { compareDecimals } from "@/lib/decimal"
import { amountMask } from "@/lib/money"
import {
  addPeriods,
  formatPeriod,
  granularityOf,
  isMonth,
  isPeriod,
  monthOf,
  periodOf,
  periodRange,
  periodTotals,
  samePeriodLastYear,
  type Granularity,
  type Month,
  type Period,
} from "@/lib/period-totals"

// CashflowSearch is the period shown, the period it is compared with, if any,
// whether categories are shown down to the leaves, the last of the year of
// months below, which tab is shown and which currency's section is shown on
// its own, kept in the URL; the current month, no comparison, top-level
// categories, the current month as the last, a year of months, the period
// tab and every currency if omitted.
type CashflowSearch = { period?: Period; compare?: Period; leaves?: true; until?: Month; span?: number; tab?: "period" | "trends"; currency?: string }

export const Route = createFileRoute("/cashflow")({
  validateSearch: (search: Record<string, unknown>): CashflowSearch => {
    // The router JSON-parses search values, so a year typed into the URL
    // arrives as a number.
    const asText = (value: unknown) => (typeof value === "number" ? String(value) : value)
    const searchPeriod = asText(search.period)
    const searchCompare = asText(search.compare)
    const period = isPeriod(searchPeriod) ? searchPeriod : undefined
    const granularity = granularityOf(period ?? "") ?? "month"
    // Every key is returned, a dropped one as undefined: the router lays the
    // result over the raw search, so a key left out would keep its raw value.
    return {
      period,
      // A comparison is only of two periods of the same length.
      compare: isPeriod(searchCompare) && granularityOf(searchCompare) === granularity ? searchCompare : undefined,
      leaves: search.leaves === true ? true : undefined,
      until: isMonth(search.until) ? search.until : undefined,
      // The series endpoint takes at most 36 periods, so the window stops at
      // three years.
      span: [6, 12, 24, 36].includes(Number(search.span)) ? Number(search.span) : undefined,
      tab: search.tab === "trends" ? "trends" : undefined,
      currency: typeof search.currency === "string" && search.currency !== "" ? search.currency : undefined,
    }
  },
  component: CashflowScreen,
})

const granularities: { value: Granularity; label: string }[] = [
  { value: "month", label: "Month" },
  { value: "quarter", label: "Quarter" },
  { value: "year", label: "Year" },
]

// comparePresets are the comparisons a click away, in the select's order.
const comparePresets = [
  { value: "none", label: "No comparison" },
  { value: "previous", label: "Previous period" },
  { value: "lastYear", label: "Same period last year" },
  { value: "custom", label: "Custom" },
] as const

type ComparePreset = (typeof comparePresets)[number]["value"]

// presetOf reads the comparison preset off the compare period, so one typed
// into the URL that matches none of them shows as custom. A year's previous
// period is its last year, so that is checked first.
function presetOf(period: Period, compare?: Period): ComparePreset {
  if (!compare) return "none"
  if (compare === samePeriodLastYear(period)) return "lastYear"
  if (compare === addPeriods(period, -1)) return "previous"
  return "custom"
}

// presetCompare is the compare period that keeps the preset when the shown
// period moves.
function presetCompare(preset: ComparePreset, period: Period, current?: Period): Period | undefined {
  switch (preset) {
    case "previous":
      return addPeriods(period, -1)
    case "lastYear":
      return samePeriodLastYear(period)
    case "custom":
      return current
    default:
      return undefined
  }
}

function CashflowScreen() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const period = search.period ?? periodOf(new Date(), "month")
  const granularity = granularityOf(period) ?? "month"
  const tab = search.tab ?? "period"
  const preset = presetOf(period, search.compare)
  // Stepping through periods should keep the reader where they are on the
  // page, not send them back to the top.
  const show = (next: CashflowSearch) => navigate({ search: (previous) => ({ ...previous, ...next }), resetScroll: false })

  const categories = useQuery(listCategoriesOptions({ query: { includeClosed: true } }))
  const currencies = useQuery(listCurrenciesOptions())
  const shown = usePeriodCashflow(period)
  const compared = usePeriodCashflow(search.compare)

  const categoryList = categories.data?.categories ?? []
  const options = { leaves: search.leaves ?? false }
  const rowsOf = (data: PeriodData) => periodTotals(data.totals, categoryList, options)
  const rows = shown.data ? rowsOf(shown.data) : []
  const breakdowns = shown.data ? cashflows(rows, shown.data.flows) : []
  const comparedRows = compared.data ? rowsOf(compared.data) : []
  const comparisons =
    search.compare && shown.data && compared.data
      ? compareCashflows({ period: search.compare, periods: comparedRows, flows: compared.data.flows }, { period, periods: rows, flows: shown.data.flows })
      : []
  // Each currency's summary chips come from its period rows and its cashflow;
  // a currency only in the flows gets a zero period.
  const summaries = new Map(
    breakdowns.map((cashflow) => [
      cashflow.currencyCode,
      periodSummary(
        rows.find((p) => p.currencyCode === cashflow.currencyCode) ?? { currencyCode: cashflow.currencyCode, income: "0", expenses: "0", net: "0", rows: [] },
        cashflow,
      ),
    ]),
  )
  const codes = currencyCodes(breakdowns, comparisons)
  const shownCodes = search.currency && codes.includes(search.currency) ? [search.currency] : codes
  const precisions = new Map(currencies.data?.currencies.map((currency) => [currency.code, currency.precision]))
  const error = categories.error ?? shown.error ?? compared.error

  return (
    <div className="flex max-w-5xl flex-col gap-6">
      <h1 className="text-2xl font-semibold">Cashflow</h1>

      <div className="flex gap-1">
        {(["period", "trends"] as const).map((name) => (
          <Button key={name} variant={tab === name ? "default" : "outline"} onClick={() => show({ tab: name === "period" ? undefined : name })}>
            {name === "period" ? "Period" : "Trends"}
          </Button>
        ))}
      </div>

      <div className="flex flex-wrap items-end gap-4">
        <div className="flex flex-col gap-2">
          <Label htmlFor="cashflow-granularity">Period</Label>
          <Select
            value={granularity}
            onValueChange={(value) => {
              const next = periodOf(new Date(), value as Granularity)
              show({ period: next, compare: search.compare && presetCompare(preset, next, search.compare) })
            }}
          >
            <SelectTrigger id="cashflow-granularity" className="w-32">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {granularities.map(({ value, label }) => (
                <SelectItem key={value} value={value}>
                  {label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <PeriodStepper label="Shown" period={period} onChange={(next) => show({ period: next, compare: presetCompare(preset, next, search.compare) })} />
        <div className="flex flex-col gap-2">
          <Label htmlFor="cashflow-compare">Compared with</Label>
          <Select
            value={preset}
            onValueChange={(value: ComparePreset) => {
              if (value === "custom") {
                show({ compare: search.compare ?? addPeriods(period, -1) })
              } else {
                show({ compare: value === "none" ? undefined : presetCompare(value, period) })
              }
            }}
          >
            <SelectTrigger id="cashflow-compare" className="w-48">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {comparePresets.map(({ value, label }) => (
                // A custom comparison needs one to customize; without one the
                // item would snap straight back to the previous period.
                <SelectItem key={value} value={value} disabled={value === "custom" && !search.compare}>
                  {label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        {search.compare && <PeriodStepper label="Comparison" period={search.compare} onChange={(next) => show({ compare: next })} />}
        <div className="flex flex-col gap-2">
          <Label htmlFor="cashflow-categories">Categories</Label>
          <Select value={search.leaves ? "leaves" : "top"} onValueChange={(value) => show({ leaves: value === "leaves" || undefined })}>
            <SelectTrigger id="cashflow-categories" className="w-40">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="top">Top level</SelectItem>
              <SelectItem value="leaves">Down to the leaves</SelectItem>
            </SelectContent>
          </Select>
        </div>
      </div>

      {error ? (
        <ProblemMessages error={error} />
      ) : categories.isPending ? (
        <p className="text-muted-foreground">Loading…</p>
      ) : tab === "trends" ? (
        <CashflowTrends
          last={search.until ?? monthOf(new Date())}
          onLastChange={(until) => show({ until })}
          span={search.span ?? 12}
          onSpanChange={(span) => show({ span: span === 12 ? undefined : span })}
          categories={categoryList}
          leaves={options.leaves}
          precisions={precisions}
        />
      ) : shown.isPending || (search.compare && compared.isPending) ? (
        <p className="text-muted-foreground">Loading…</p>
      ) : breakdowns.length === 0 && comparisons.length === 0 ? (
        <p className="text-muted-foreground">No money moved in {formatPeriod(period)}.</p>
      ) : (
        <>
          {codes.length > 1 && (
            <div className="flex flex-wrap gap-1">
              <Button variant={!search.currency ? "default" : "outline"} size="sm" onClick={() => show({ currency: undefined })}>
                All
              </Button>
              {codes.map((code) => (
                <Button key={code} variant={search.currency === code ? "default" : "outline"} size="sm" onClick={() => show({ currency: code })}>
                  {code}
                </Button>
              ))}
            </div>
          )}
          {shownCodes.map((currencyCode) => (
            <CurrencySection
              key={currencyCode}
              currencyCode={currencyCode}
              precision={precisions.get(currencyCode)}
              period={period}
              compare={search.compare}
              cashflow={breakdowns.find((b) => b.currencyCode === currencyCode)}
              comparison={comparisons.find((c) => c.currencyCode === currencyCode)}
              summary={summaries.get(currencyCode)}
            />
          ))}
        </>
      )}
    </div>
  )
}

function currencyCodes(breakdowns: CurrencyCashflow[], comparisons: CurrencyComparison[]): string[] {
  return [...new Set([...breakdowns, ...comparisons].map((x) => x.currencyCode))].sort((a, b) => a.localeCompare(b))
}

type PeriodData = { totals: CategoryTotal[]; flows: CurrencyFlows[] }

// usePeriodCashflow loads a period's category totals and flows, or nothing
// without a period. The queries need a range even when off, so an unused one
// stands in. The last period stays on screen while the next loads, so the
// page keeps its height.
function usePeriodCashflow(period: Period | undefined): { data?: PeriodData; isPending: boolean; error: unknown } {
  const range = periodRange(period ?? "2000")
  const keep = { enabled: period !== undefined, placeholderData: keepPreviousData }
  const totals = useQuery({ ...getCategoryTotalsOptions({ query: range }), ...keep })
  const flows = useQuery({ ...getCashflowFlowsOptions({ query: range }), ...keep })
  return {
    data: totals.data && flows.data ? { totals: totals.data.totals, flows: flows.data.flows } : undefined,
    isPending: totals.isPending || flows.isPending,
    error: totals.error ?? flows.error,
  }
}

function PeriodStepper({ label, period, onChange }: { label: string; period: Period; onChange: (next: Period) => void }) {
  return (
    <div className="flex flex-col gap-2">
      <Label>{label}</Label>
      <div className="flex items-center gap-1">
        <Button variant="ghost" size="icon" aria-label={`${label}: previous`} onClick={() => onChange(addPeriods(period, -1))}>
          <ChevronLeft />
        </Button>
        <span className="min-w-32 text-center tabular-nums">{formatPeriod(period)}</span>
        <Button variant="ghost" size="icon" aria-label={`${label}: next`} onClick={() => onChange(addPeriods(period, 1))}>
          <ChevronRight />
        </Button>
      </div>
    </div>
  )
}

type CurrencySectionProps = {
  currencyCode: string
  precision?: number
  period: Period
  compare?: Period
  cashflow?: CurrencyCashflow
  comparison?: CurrencyComparison
  summary?: PeriodSummary
}

function CurrencySection({ currencyCode, precision, period, compare, cashflow, comparison, summary }: CurrencySectionProps) {
  const formatAmount = useFormatAmount()
  const { hidden } = usePrivacy()
  const format = (amount: string) => formatAmount(amount, currencyCode, precision)
  const charted = cashflow && cashflow.total !== "0"

  return (
    <Card>
      <CardHeader>
        <CardTitle>{currencyCode}</CardTitle>
        <CardDescription>
          {formatPeriod(period)}
          {charted && <> · {format(cashflow.total)} in and out</>}
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-6">
        {summary && (
          <div className="grid gap-3 sm:grid-cols-4">
            <SummaryChip label="Income" value={format(summary.income)} />
            <SummaryChip label="Expenses" value={format(summary.expenses)} />
            <SummaryChip label="Net" value={format(summary.net)} />
            <SummaryChip
              label="Savings rate"
              value={hidden ? `${amountMask}%` : summary.savingsRate === undefined ? "—" : `${summary.savingsRate}%`}
            />
          </div>
        )}
        {charted ? (
          <CashflowChart cashflow={cashflow} format={format} />
        ) : (
          <p className="text-muted-foreground">No money moved in {currencyCode} in {formatPeriod(period)}.</p>
        )}
        {cashflow?.gainUnknown && (
          <p className="text-sm text-muted-foreground">
            A sale had a cost that cannot be told, so it shows only in what came from investments, with no gain or loss.
          </p>
        )}
        {compare && comparison && <ComparisonTable comparison={comparison} compare={compare} period={period} format={format} />}
      </CardContent>
    </Card>
  )
}

const groupLabels: Record<ComparisonLine["group"], string | undefined> = { income: "income", expense: undefined, flow: "flow" }

function ComparisonTable({
  comparison,
  compare,
  period,
  format,
}: {
  comparison: CurrencyComparison
  compare: Period
  period: Period
  format: (amount: string) => string
}) {
  const { hidden } = usePrivacy()
  return (
    <div className="flex flex-col gap-2">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Line</TableHead>
            <TableHead className="text-right">{formatPeriod(compare)}</TableHead>
            <TableHead className="text-right">{formatPeriod(period)}</TableHead>
            <TableHead className="text-right">Change</TableHead>
            <TableHead className="text-right">%</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {comparison.lines.map((line) => (
            <TableRow key={line.key}>
              <TableCell>
                <span className="flex items-center gap-2">
                  {line.name}
                  {groupLabels[line.group] && <Badge variant="secondary">{groupLabels[line.group]}</Badge>}
                </span>
              </TableCell>
              <TableCell className="text-right tabular-nums">{format(line.a)}</TableCell>
              <TableCell className="text-right tabular-nums">{format(line.b)}</TableCell>
              <TableCell className="text-right tabular-nums">{hidden ? format(line.change) : formatChange(line.change, format)}</TableCell>
              <TableCell className="text-right tabular-nums">{hidden ? `${amountMask}%` : formatPercent(line.percent)}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {(comparison.gainUnknownA || comparison.gainUnknownB) && (
        <p className="text-sm text-muted-foreground">
          A sale in {comparison.gainUnknownA ? formatPeriod(compare) : formatPeriod(period)}
          {comparison.gainUnknownA && comparison.gainUnknownB && ` and ${formatPeriod(period)}`} had a cost that cannot be
          told, so its gain or loss is missing.
        </p>
      )}
    </div>
  )
}

// formatChange shows a rise with a plus, as a fall shows with a minus. Privacy
// mode skips it, and the percentage, since the mask hides which way it went.
function formatChange(change: string, format: (amount: string) => string): string {
  return compareDecimals(change, "0") > 0 ? `+${format(change)}` : format(change)
}

// formatPercent shows a percentage change, with ±∞ for a change from zero.
function formatPercent(percent: string): string {
  switch (percent) {
    case "Infinity":
      return "+∞"
    case "-Infinity":
      return "−∞"
    case "NaN":
      return "—"
    default:
      return `${percent.startsWith("-") ? "" : "+"}${percent}%`
  }
}
