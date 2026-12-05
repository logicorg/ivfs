import { keepPreviousData, useQuery } from "@tanstack/react-query"
import { createFileRoute } from "@tanstack/react-router"
import { ChevronLeft, ChevronRight } from "lucide-react"
import { useId, type ReactElement, type SVGProps } from "react"
import { Layer, Rectangle, ResponsiveContainer, Sankey } from "recharts"
import type { LinkProps, NodeProps } from "recharts/types/chart/Sankey"

import type { CategoryTotal, CurrencyFlows } from "@/api"
import { getCashflowFlowsOptions, getCategoryTotalsOptions, listCategoriesOptions, listCurrenciesOptions } from "@/api/@tanstack/react-query.gen"
import { CashflowTrends } from "@/components/cashflow-trends"
import { ProblemMessages } from "@/components/form-fields"
import { useFormatAmount, usePrivacy } from "@/components/privacy-provider"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { cashflows, sankeyData, type CashflowNode, type CurrencyCashflow } from "@/lib/cashflow"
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
  type Granularity,
  type Month,
  type Period,
} from "@/lib/period-totals"

// CashflowSearch is the period shown, the period it is compared with, if any,
// whether categories are shown down to the leaves, and the last of the year
// of months below, kept in the URL; the current month, no comparison,
// top-level categories and a year up to the current month if omitted.
type CashflowSearch = { period?: Period; compare?: Period; leaves?: true; until?: Month }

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
      ...(isMonth(search.until) ? { until: search.until } : {}),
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

      {categories.data && (
        <CashflowTrends
          last={search.until ?? monthOf(new Date())}
          onLastChange={(until) => show({ until })}
          categories={categoryList}
          leaves={options.leaves}
          precisions={precisions}
        />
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

// kindColors gives the chart three hues, the most it can tell apart for every
// reader: money coming in, money going out, and money kept, whether saved or
// invested, on either side. The currency in the middle is neutral.
const keptKinds: CashflowNode["kind"][] = ["saved", "fromSavings", "invested", "fromInvestments"]

function nodeColor(node: CashflowNode, side: "source" | "currency" | "target"): string {
  if (side === "currency") return "var(--muted-foreground)"
  if (keptKinds.includes(node.kind)) return "var(--viz-flow-kept)"
  return side === "source" ? "var(--viz-flow-in)" : "var(--viz-flow-out)"
}

// The smallest a node is drawn, so a flow far smaller than the rest still shows.
const minNodeHeight = 3
// The gap between nodes on one side, which keeps their labels apart.
const nodeGap = 28

function CashflowChart({ cashflow, format }: { cashflow: CurrencyCashflow; format: (amount: string) => string }) {
  const data = sankeyData(cashflow)
  const middle = cashflow.sources.length
  const sideOf = (index: number) => (index < middle ? "source" : index === middle ? "currency" : "target")
  // Gradient ids must be unique on the page and valid in url(#...).
  const gradientId = useId().replace(/[^a-zA-Z0-9_-]/g, "")
  // The taller side sets the height, so every node keeps room for its label.
  const height = Math.max(240, (nodeGap + 12) * Math.max(cashflow.sources.length, cashflow.targets.length))

  const node = ({ x, y, width, height: nodeHeight, index, payload }: NodeProps) => {
    const cashflowNode = payload as unknown as CashflowNode
    const side = sideOf(index)
    const drawn = Math.max(nodeHeight, minNodeHeight)
    const textX = side === "source" ? x - 8 : x + width + 8
    return (
      <Layer key={`node-${index}`}>
        <Rectangle
          x={x}
          y={y + (nodeHeight - drawn) / 2}
          width={width}
          height={drawn}
          radius={2}
          fill={nodeColor(cashflowNode, side)}
        />
        {side !== "currency" && (
          <text
            x={textX}
            y={y + nodeHeight / 2}
            textAnchor={side === "source" ? "end" : "start"}
            dominantBaseline="middle"
            fontSize={12}
          >
            <tspan fill="var(--foreground)" fontWeight={500}>
              {cashflowNode.name}
            </tspan>
            <tspan fill="var(--muted-foreground)" dx={6}>
              {format(cashflowNode.amount)}
            </tspan>
          </text>
        )}
      </Layer>
    )
  }

  // link takes the colour of its outer node, not the neutral currency's, and
  // fades towards the middle, so each side reads as one colour.
  const link = (props: LinkProps) => {
    const { sourceX, targetX, sourceY, targetY, sourceControlX, targetControlX, linkWidth, index, payload } = props
    const inbound = sideOf(data.links[index].source) === "source"
    const outer = (inbound ? payload.source : payload.target) as unknown as CashflowNode
    const color = nodeColor(outer, inbound ? "source" : "target")
    const id = `${gradientId}-link-${index}`
    return (
      <Layer key={`link-${index}`}>
        <defs>
          <linearGradient id={id} gradientUnits="userSpaceOnUse" x1={sourceX} x2={targetX} y1={0} y2={0}>
            <stop offset="0%" stopColor={color} stopOpacity={inbound ? 0.5 : 0.2} />
            <stop offset="100%" stopColor={color} stopOpacity={inbound ? 0.2 : 0.5} />
          </linearGradient>
        </defs>
        <path
          d={`M${sourceX},${sourceY} C${sourceControlX},${sourceY} ${targetControlX},${targetY} ${targetX},${targetY}`}
          fill="none"
          stroke={`url(#${id})`}
          strokeWidth={Math.max(linkWidth, 1)}
          className="transition-opacity hover:opacity-100 opacity-80"
        />
      </Layer>
    ) as unknown as ReactElement<SVGProps<SVGPathElement>>
  }

  // Each side's margin fits its longest label, so narrow screens keep room
  // for the chart.
  const labelWidth = (nodes: CashflowNode[]) =>
    Math.min(240, 16 + 7 * Math.max(0, ...nodes.map((n) => n.name.length + format(n.amount).length + 1)))

  return (
    <div style={{ height }}>
      <ResponsiveContainer width="100%" height="100%">
        <Sankey
          data={data}
          node={node}
          link={link}
          sort={false}
          nodePadding={nodeGap}
          nodeWidth={8}
          margin={{ top: 8, right: labelWidth(cashflow.targets), bottom: 8, left: labelWidth(cashflow.sources) }}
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
