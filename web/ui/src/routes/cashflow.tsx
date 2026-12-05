import { useQuery } from "@tanstack/react-query"
import { createFileRoute } from "@tanstack/react-router"
import { ChevronLeft, ChevronRight } from "lucide-react"
import { Layer, Rectangle, ResponsiveContainer, Sankey } from "recharts"
import type { NodeProps } from "recharts/types/chart/Sankey"

import type { CategoryTotal, CurrencyFlows } from "@/api"
import { getCashflowFlowsOptions, getCategoryTotalsOptions, listCategoriesOptions, listCurrenciesOptions } from "@/api/@tanstack/react-query.gen"
import { ProblemMessages } from "@/components/form-fields"
import { useFormatAmount } from "@/components/privacy-provider"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { cashflows, sankeyData, type CashflowNode, type CurrencyCashflow } from "@/lib/cashflow"
import { compareCashflows, type ComparisonLine, type CurrencyComparison } from "@/lib/cashflow-comparison"
import {
  addPeriods,
  formatPeriod,
  granularityOf,
  isPeriod,
  periodOf,
  periodRange,
  periodTotals,
  type Granularity,
  type Period,
} from "@/lib/period-totals"

// CashflowSearch is the period shown, the period it is compared with, if any,
// and whether categories are shown down to the leaves, kept in the URL; the
// current month, no comparison and top-level categories if omitted.
type CashflowSearch = { period?: Period; compare?: Period; leaves?: true }

export const Route = createFileRoute("/cashflow")({
  validateSearch: (search: Record<string, unknown>): CashflowSearch => {
    // The router JSON-parses search values, so a year typed into the URL
    // arrives as a number.
    const asText = (value: unknown) => (typeof value === "number" ? String(value) : value)
    const searchPeriod = asText(search.period)
    const searchCompare = asText(search.compare)
    const period = isPeriod(searchPeriod) ? searchPeriod : undefined
    const granularity = granularityOf(period ?? "") ?? "month"
    return {
      ...(period ? { period } : {}),
      // A comparison is only of two periods of the same length.
      ...(isPeriod(searchCompare) && granularityOf(searchCompare) === granularity ? { compare: searchCompare } : {}),
      ...(search.leaves === true ? { leaves: true } : {}),
    }
  },
  component: CashflowScreen,
})

const granularities: { value: Granularity; label: string }[] = [
  { value: "month", label: "Month" },
  { value: "quarter", label: "Quarter" },
  { value: "year", label: "Year" },
]

function CashflowScreen() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const period = search.period ?? periodOf(new Date(), "month")
  const granularity = granularityOf(period) ?? "month"
  const show = (next: CashflowSearch) => navigate({ search: (previous) => ({ ...previous, ...next }) })

  const categories = useQuery(listCategoriesOptions({ query: { includeClosed: true } }))
  const currencies = useQuery(listCurrenciesOptions())
  const shown = usePeriodCashflow(period)
  const compared = usePeriodCashflow(search.compare)

  const categoryList = categories.data?.categories ?? []
  const options = { leaves: search.leaves ?? false }
  const rowsOf = (data: PeriodData) => periodTotals(data.totals, categoryList, options)
  const breakdowns = shown.data ? cashflows(rowsOf(shown.data), shown.data.flows) : []
  const comparisons =
    search.compare && shown.data && compared.data
      ? compareCashflows(
          { period: search.compare, periods: rowsOf(compared.data), flows: compared.data.flows },
          { period, periods: rowsOf(shown.data), flows: shown.data.flows },
        )
      : []
  const precisions = new Map(currencies.data?.currencies.map((currency) => [currency.code, currency.precision]))
  const error = categories.error ?? shown.error ?? compared.error

  return (
    <div className="flex max-w-5xl flex-col gap-6">
      <h1 className="text-2xl font-semibold">Cashflow</h1>

      <div className="flex flex-wrap items-end gap-4">
        <div className="flex flex-col gap-2">
          <Label htmlFor="cashflow-granularity">Period</Label>
          <Select
            value={granularity}
            onValueChange={(value) => {
              const next = periodOf(new Date(), value as Granularity)
              show({ period: next, compare: search.compare && addPeriods(next, -1) })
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
        <PeriodStepper label="Shown" period={period} onChange={(next) => show({ period: next })} />
        {search.compare ? (
          <>
            <PeriodStepper label="Compared with" period={search.compare} onChange={(next) => show({ compare: next })} />
            <Button variant="outline" onClick={() => show({ compare: undefined })}>
              Stop comparing
            </Button>
          </>
        ) : (
          <Button variant="outline" onClick={() => show({ compare: addPeriods(period, -1) })}>
            Compare
          </Button>
        )}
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
      ) : categories.isPending || shown.isPending || (search.compare && compared.isPending) ? (
        <p className="text-muted-foreground">Loading…</p>
      ) : breakdowns.length === 0 && comparisons.length === 0 ? (
        <p className="text-muted-foreground">No money moved in {formatPeriod(period)}.</p>
      ) : (
        currencyCodes(breakdowns, comparisons).map((currencyCode) => (
          <CurrencySection
            key={currencyCode}
            currencyCode={currencyCode}
            precision={precisions.get(currencyCode)}
            period={period}
            compare={search.compare}
            cashflow={breakdowns.find((b) => b.currencyCode === currencyCode)}
            comparison={comparisons.find((c) => c.currencyCode === currencyCode)}
          />
        ))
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
// stands in.
function usePeriodCashflow(period: Period | undefined): { data?: PeriodData; isPending: boolean; error: unknown } {
  const range = periodRange(period ?? "2000")
  const totals = useQuery({ ...getCategoryTotalsOptions({ query: range }), enabled: period !== undefined })
  const flows = useQuery({ ...getCashflowFlowsOptions({ query: range }), enabled: period !== undefined })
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
}

function CurrencySection({ currencyCode, precision, period, compare, cashflow, comparison }: CurrencySectionProps) {
  const formatAmount = useFormatAmount()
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

// nodeColors tells the sides apart: what came in, the currency, what went out.
const nodeColors = { source: "var(--viz-investments)", currency: "var(--muted-foreground)", target: "var(--viz-liabilities)" }

function CashflowChart({ cashflow, format }: { cashflow: CurrencyCashflow; format: (amount: string) => string }) {
  const data = sankeyData(cashflow)
  const middle = cashflow.sources.length
  // The taller side sets the height, so labels do not overlap.
  const height = Math.max(240, 36 * Math.max(cashflow.sources.length, cashflow.targets.length))

  const node = ({ x, y, width, height: nodeHeight, index, payload }: NodeProps) => {
    const { name, amount } = payload as unknown as CashflowNode
    const side = index < middle ? "source" : index === middle ? "currency" : "target"
    const textX = side === "source" ? x - 6 : x + width + 6
    return (
      <Layer key={`node-${index}`}>
        <Rectangle x={x} y={y} width={width} height={nodeHeight} fill={nodeColors[side]} fillOpacity={0.9} />
        {side !== "currency" && (
          <text
            x={textX}
            y={y + nodeHeight / 2}
            textAnchor={side === "source" ? "end" : "start"}
            dominantBaseline="middle"
            fontSize={12}
            fill="var(--foreground)"
          >
            {name} · {format(amount)}
          </text>
        )}
      </Layer>
    )
  }

  return (
    <div style={{ height }}>
      <ResponsiveContainer width="100%" height="100%">
        <Sankey
          data={data}
          node={node}
          sort={false}
          nodePadding={16}
          nodeWidth={10}
          margin={{ top: 8, right: 220, bottom: 8, left: 220 }}
          link={{ stroke: "var(--muted-foreground)", strokeOpacity: 0.25 }}
        />
      </ResponsiveContainer>
    </div>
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
              <TableCell className="text-right tabular-nums">{format(line.change)}</TableCell>
              <TableCell className="text-right tabular-nums">{formatPercent(line.percent)}</TableCell>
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
