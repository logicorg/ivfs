import { useQuery } from "@tanstack/react-query"
import { createFileRoute, Link } from "@tanstack/react-router"
import { ChevronLeft, ChevronRight, Download } from "lucide-react"
import { useState } from "react"
import { Area, ComposedChart, Line, ReferenceArea, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts"

import type { Currency, ProviderError } from "@/api"
import { listCurrenciesOptions, retrieveUserSettingsOptions } from "@/api/@tanstack/react-query.gen"
import { ProblemMessages } from "@/components/form-fields"
import { NetWorthAllocation } from "@/components/net-worth-allocation"
import { NetWorthGrowth } from "@/components/net-worth-growth"
import { SummaryChip } from "@/components/summary-chip"
import { useFormatAmount, usePrivacy } from "@/components/privacy-provider"
import { Button } from "@/components/ui/button"
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { useNetWorth } from "@/hooks/use-net-worth"
import { useProviderChoices } from "@/hooks/use-provider-choices"
import { compareDecimals } from "@/lib/decimal"
import { formatDate, localDate } from "@/lib/dates"
import { amountMask } from "@/lib/money"
import { netWorthCsv, netWorthCsvName } from "@/lib/net-worth-csv"
import { allocationAt, flaggedStretches, monthsBefore, rangeSummary, type Interval, type NetWorthPoint } from "@/lib/net-worth-series"

// NetWorthSearch is the range, the reporting currency, the interval and the
// tab shown, kept in the URL so a view can be bookmarked; the last year, the
// default currency, the interval the range calls for and the chart tab if
// omitted.
type NetWorthSearch = { from?: string; to?: string; currencyId?: number; interval?: Interval; tab?: "chart" | "allocation" | "growth" | "table" }

const isDate = (value: unknown): value is string => typeof value === "string" && /^\d{4}-\d{2}-\d{2}$/.test(value)
const isInterval = (value: unknown): value is Interval => value === "day" || value === "week" || value === "month"
const isTab = (value: unknown): value is NonNullable<NetWorthSearch["tab"]> =>
  value === "chart" || value === "allocation" || value === "growth" || value === "table"

export const Route = createFileRoute("/net-worth")({
  validateSearch: (search: Record<string, unknown>): NetWorthSearch => {
    const currencyId = Number(search.currencyId)
    // Every key is returned, a dropped one as undefined: the router lays the
    // result over the raw search, so a key left out would keep its raw value.
    return {
      from: isDate(search.from) ? search.from : undefined,
      to: isDate(search.to) ? search.to : undefined,
      currencyId: Number.isInteger(currencyId) && currencyId > 0 ? currencyId : undefined,
      interval: isInterval(search.interval) ? search.interval : undefined,
      tab: isTab(search.tab) ? search.tab : undefined,
    }
  },
  component: NetWorthScreen,
})

// The ranges a click away, in months back from the end, plus the year to date
// and everything, which set the start themselves.
const presets = [
  { label: "3M", months: 3 },
  { label: "1Y", months: 12 },
  { label: "5Y", months: 60 },
  { label: "YTD", ytd: true },
  { label: "All", all: true },
] as const

const intervals: { value: Interval | "auto"; label: string }[] = [
  { value: "auto", label: "Auto" },
  { value: "day", label: "Daily" },
  { value: "week", label: "Weekly" },
  { value: "month", label: "Monthly" },
]

const tabs = [
  { value: "chart", label: "Chart" },
  { value: "allocation", label: "Allocation" },
  { value: "growth", label: "Growth" },
  { value: "table", label: "Table" },
] as const

function NetWorthScreen() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const settings = useQuery(retrieveUserSettingsOptions())
  const currencies = useQuery(listCurrenciesOptions())

  const to = search.to ?? localDate(new Date())
  const from = search.from ?? monthsBefore(to, 12)
  const currencyId = search.currencyId ?? settings.data?.defaultCurrencyId
  const show = (next: NetWorthSearch) => navigate({ search: (previous) => ({ ...previous, ...next }) })

  return (
    <div className="flex max-w-5xl flex-col gap-6">
      <h1 className="text-2xl font-semibold">Net worth</h1>

      <div className="flex flex-wrap items-end gap-4">
        <div className="flex flex-col gap-2">
          <Label htmlFor="net-worth-from">From</Label>
          <Input
            id="net-worth-from"
            type="date"
            value={from}
            max={to}
            onChange={(event) => isDate(event.target.value) && show({ from: event.target.value })}
          />
        </div>
        <div className="flex flex-col gap-2">
          <Label htmlFor="net-worth-to">To</Label>
          <Input
            id="net-worth-to"
            type="date"
            value={to}
            min={from}
            onChange={(event) => isDate(event.target.value) && show({ to: event.target.value })}
          />
        </div>
        <div className="flex gap-1">
          {presets.map((preset) => (
            <Button
              key={preset.label}
              variant="outline"
              onClick={() =>
                show({
                  from:
                    "months" in preset
                      ? monthsBefore(to, preset.months)
                      : "ytd" in preset
                        ? `${to.slice(0, 4)}-01-01`
                        : // Everything the ledger has: far enough back that any
                          // balance is included.
                          "2000-01-01",
                })
              }
            >
              {preset.label}
            </Button>
          ))}
        </div>
        <div className="flex flex-col gap-2">
          <Label htmlFor="net-worth-interval">Interval</Label>
          <Select value={search.interval ?? "auto"} onValueChange={(value) => show({ interval: value === "auto" ? undefined : (value as Interval) })}>
            <SelectTrigger id="net-worth-interval" className="w-32">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {intervals.map(({ value, label }) => (
                <SelectItem key={value} value={value}>
                  {label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <div className="flex flex-col gap-2">
          <Label htmlFor="net-worth-currency">Currency</Label>
          <Select
            value={currencyId === undefined ? "" : String(currencyId)}
            onValueChange={(value) => show({ currencyId: Number(value) })}
          >
            <SelectTrigger id="net-worth-currency" className="w-40">
              <SelectValue placeholder="Pick one" />
            </SelectTrigger>
            <SelectContent>
              {[...(currencies.data?.currencies ?? [])]
                .sort((a, b) => a.code.localeCompare(b.code))
                .map((currency) => (
                  <SelectItem key={currency.id} value={String(currency.id)}>
                    {currency.code}
                  </SelectItem>
                ))}
            </SelectContent>
          </Select>
        </div>
      </div>

      {settings.isPending ? (
        <p className="text-muted-foreground">Loading…</p>
      ) : settings.isError ? (
        <ProblemMessages error={settings.error} />
      ) : currencyId === undefined ? (
        <p className="text-muted-foreground">
          Pick the currency to show net worth in, or set a default in{" "}
          <Link to="/settings" className="underline">
            settings
          </Link>
          .
        </p>
      ) : from > to ? (
        <p className="text-muted-foreground">The range ends before it starts; move From or To.</p>
      ) : (
        <NetWorthReport from={from} to={to} currencyId={currencyId} interval={search.interval} tab={search.tab ?? "chart"} />
      )}
    </div>
  )
}

function NetWorthReport({
  from,
  to,
  currencyId,
  interval,
  tab,
}: {
  from: string
  to: string
  currencyId: number
  interval?: Interval
  tab: NonNullable<NetWorthSearch["tab"]>
}) {
  const { chosen } = useProviderChoices()
  const navigate = Route.useNavigate()
  const netWorth = useNetWorth(from, to, currencyId, chosen, interval)
  const show = (next: NetWorthSearch) => navigate({ search: (previous) => ({ ...previous, ...next }), resetScroll: false })

  if (netWorth.status === "pending") {
    return <p className="text-muted-foreground">Loading…</p>
  }
  if (netWorth.status === "error") {
    return <ProblemMessages error={netWorth.error} />
  }
  const { points, currency, providerErrors, valuation } = netWorth
  const summary = rangeSummary(points)
  return (
    <>
      {summary && <SummaryChips summary={summary} currency={currency} />}
      <div className="flex gap-1">
        {tabs.map(({ value, label }) => (
          <Button key={value} variant={tab === value ? "default" : "outline"} onClick={() => show({ tab: value === "chart" ? undefined : value })}>
            {label}
          </Button>
        ))}
      </div>
      {tab === "chart" && (
        <Card>
          <CardHeader>
            <CardTitle>Over time</CardTitle>
            <CardDescription>
              In {currency.code}, at each date's rates. Shaded dates leave out a holding without a value or money
              without a rate; the table lists what.
            </CardDescription>
            <CardAction>
              <Button
                variant="outline"
                onClick={() => download(netWorthCsv(points, currency.code), netWorthCsvName(currency.code, from, to))}
              >
                <Download />
                CSV
              </Button>
            </CardAction>
          </CardHeader>
          <CardContent>
            <NetWorthChart points={points} currency={currency} />
            <ProviderErrors errors={providerErrors} />
          </CardContent>
        </Card>
      )}
      {tab === "allocation" && (
        <Card>
          <CardHeader>
            <CardTitle>Allocation</CardTitle>
            <CardDescription>
              What the net worth at {day(points.at(-1)?.date ?? to)} is made of, in {currency.code}.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <NetWorthAllocation allocation={allocationAt(points.at(-1)?.date ?? to, valuation)} currency={currency} />
          </CardContent>
        </Card>
      )}
      {tab === "growth" && (
        <Card>
          <CardHeader>
            <CardTitle>Growth</CardTitle>
            <CardDescription>The change in net worth over each interval, and the fall below the running peak.</CardDescription>
          </CardHeader>
          <CardContent>
            <NetWorthGrowth points={points} currency={currency} />
          </CardContent>
        </Card>
      )}
      {tab === "table" && (
        <Card>
          <CardHeader>
            <CardTitle>By date</CardTitle>
          </CardHeader>
          <CardContent>
            <NetWorthTable points={points} currency={currency} />
          </CardContent>
        </Card>
      )}
    </>
  )
}

// SummaryChips is the range in a nutshell: the net worth at the end, the
// change over the range and as a percentage, and the best and worst
// intervals. Privacy mode masks the percentage and drops the signs, since
// the mask hides which way they went.
function SummaryChips({ summary, currency }: { summary: NonNullable<ReturnType<typeof rangeSummary>>; currency: Currency }) {
  const formatAmount = useFormatAmount()
  const { hidden } = usePrivacy()
  const format = (amount: string) => formatAmount(amount, currency.code, currency.precision)
  // Privacy mode drops the plus too, since the mask hides which way it went.
  const signed = (amount: string) => (hidden || compareDecimals(amount, "0") <= 0 ? format(amount) : `+${format(amount)}`)
  const interval = (delta?: { date: string; delta: string }) => (delta ? `${signed(delta.delta)} · ${day(delta.date)}` : "—")
  return (
    <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
      <SummaryChip label="Net worth" value={format(summary.current)} />
      <SummaryChip label="Change" value={signed(summary.change)} />
      <SummaryChip label="Change %" value={summary.changePercent === undefined ? "—" : hidden ? `${amountMask}%` : `${summary.changePercent}%`} />
      <SummaryChip label="Best interval" value={interval(summary.best)} />
      <SummaryChip label="Worst interval" value={interval(summary.worst)} />
    </div>
  )
}

// day shows a chart date, a UTC day, as a date: in the reader's own zone it
// could be the day before.
const day = (date: string) => formatDate(date, false, undefined, "UTC")

// The series, drawn as stacked areas: what is held above zero, what is owed
// below it, and net worth as the line between.
const series = [
  { key: "balances", label: "Balances", color: "var(--viz-balances)" },
  { key: "investments", label: "Investments", color: "var(--viz-investments)" },
  { key: "liabilities", label: "Liabilities", color: "var(--viz-liabilities)" },
] as const

function NetWorthChart({ points, currency }: { points: NetWorthPoint[]; currency: Currency }) {
  // Numbers only place the marks; every figure shown is formatted from the
  // exact strings.
  const data = points.map((point) => ({
    point,
    date: point.date,
    balances: Number(point.balances),
    investments: Number(point.investments),
    liabilities: -Number(point.liabilities),
    netWorth: Number(point.netWorth),
  }))
  const compact = new Intl.NumberFormat(undefined, { notation: "compact", maximumFractionDigits: 1 })
  // The axis has no currency to mask with, and a tick of "****" says
  // nothing, so privacy mode drops the ticks and keeps the shape.
  const { hidden } = usePrivacy()

  return (
    <div className="flex flex-col gap-3">
      <ul className="flex flex-wrap gap-4 text-sm text-muted-foreground">
        {series.map(({ key, label, color }) => (
          <li key={key} className="flex items-center gap-2">
            <span className="size-3 rounded-sm" style={{ background: color }} />
            {label}
          </li>
        ))}
        <li className="flex items-center gap-2">
          <span className="h-0.5 w-4 bg-foreground" />
          Net worth
        </li>
        <li className="flex items-center gap-2">
          <span className="h-3 w-4 rounded-sm bg-muted-foreground/12" />
          leaves something out
        </li>
      </ul>
      <div className="h-80">
        <ResponsiveContainer width="100%" height="100%">
          <ComposedChart data={data} stackOffset="sign" margin={{ top: 8, right: 8, bottom: 0, left: 8 }}>
            {flaggedStretches(points).map(({ from, to }) => (
              <ReferenceArea key={from} x1={from} x2={to} fill="var(--muted-foreground)" fillOpacity={0.12} ifOverflow="hidden" />
            ))}
            <XAxis
              dataKey="date"
              tickFormatter={day}
              tick={{ fill: "var(--muted-foreground)", fontSize: 12 }}
              stroke="var(--border)"
              minTickGap={32}
            />
            <YAxis
              tickFormatter={(value: number) => compact.format(value)}
              tick={hidden ? false : { fill: "var(--muted-foreground)", fontSize: 12 }}
              stroke="var(--border)"
              width={56}
            />
            <Tooltip
              content={({ active, payload }) => {
                const point = active ? (payload?.[0]?.payload as { point: NetWorthPoint } | undefined)?.point : undefined
                return point ? <PointTooltip point={point} currency={currency} /> : null
              }}
              cursor={{ stroke: "var(--muted-foreground)", strokeDasharray: "3 3" }}
            />
            {series.map(({ key, color }) => (
              <Area
                key={key}
                dataKey={key}
                stackId="net-worth"
                type="linear"
                stroke={color}
                strokeWidth={2}
                fill={color}
                fillOpacity={0.15}
                isAnimationActive={false}
              />
            ))}
            <Line
              dataKey="netWorth"
              type="linear"
              stroke="var(--foreground)"
              strokeWidth={2}
              dot={false}
              isAnimationActive={false}
            />
          </ComposedChart>
        </ResponsiveContainer>
      </div>
    </div>
  )
}

function PointTooltip({ point, currency }: { point: NetWorthPoint; currency: Currency }) {
  const formatAmount = useFormatAmount()
  const format = (amount: string) => formatAmount(amount, currency.code, currency.precision)
  return (
    <div className="rounded-md border bg-popover px-3 py-2 text-sm text-popover-foreground shadow-md">
      <p className="font-medium">{day(point.date)}</p>
      <dl className="grid grid-cols-[auto_auto] gap-x-4 tabular-nums">
        {series.map(({ key, label, color }) => (
          <div key={key} className="contents">
            <dt className="flex items-center gap-2 text-muted-foreground">
              <span className="size-2 rounded-sm" style={{ background: color }} />
              {label}
            </dt>
            <dd className="text-right">{format(point[key])}</dd>
          </div>
        ))}
        <dt className="font-medium">Net worth</dt>
        <dd className="text-right font-medium">{format(point.netWorth)}</dd>
      </dl>
      {point.flags.length > 0 && <p className="mt-1 text-muted-foreground">Leaves out: {point.flags.join("; ")}</p>}
    </div>
  )
}

// tablePageSize is how many dates one page of the table lists; the rest are
// a click away.
const tablePageSize = 12

function NetWorthTable({ points, currency }: { points: NetWorthPoint[]; currency: Currency }) {
  const formatAmount = useFormatAmount()
  const format = (amount: string) => formatAmount(amount, currency.code, currency.precision)
  const [page, setPage] = useState(0)
  // Newest first, so the page starts at the end of the range.
  const rows = [...points].reverse()
  const pages = Math.max(1, Math.ceil(rows.length / tablePageSize))
  // The range can shrink under the page, so the page is clamped to the last
  // one.
  const current = Math.min(page, pages - 1)
  const shown = rows.slice(current * tablePageSize, (current + 1) * tablePageSize)
  return (
    <div className="flex flex-col gap-3">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Date</TableHead>
            <TableHead className="text-right">Balances</TableHead>
            <TableHead className="text-right">Investments</TableHead>
            <TableHead className="text-right">Liabilities</TableHead>
            <TableHead className="text-right">Net worth</TableHead>
            <TableHead>Leaves out</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {shown.map((point) => (
            <TableRow key={point.date}>
              <TableCell>{day(point.date)}</TableCell>
              <TableCell className="text-right tabular-nums">{format(point.balances)}</TableCell>
              <TableCell className="text-right tabular-nums">{format(point.investments)}</TableCell>
              <TableCell className="text-right tabular-nums">{format(point.liabilities)}</TableCell>
              <TableCell className="text-right font-medium tabular-nums">{format(point.netWorth)}</TableCell>
              <TableCell className="text-muted-foreground">{point.flags.join("; ")}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {pages > 1 && (
        <div className="flex items-center justify-end gap-2 text-sm text-muted-foreground">
          <Button variant="outline" size="sm" disabled={current === 0} onClick={() => setPage(current - 1)} aria-label="Earlier dates">
            <ChevronLeft />
          </Button>
          <span className="tabular-nums">
            {current * tablePageSize + 1}–{Math.min((current + 1) * tablePageSize, rows.length)} of {rows.length}
          </span>
          <Button variant="outline" size="sm" disabled={current >= pages - 1} onClick={() => setPage(current + 1)} aria-label="Later dates">
            <ChevronRight />
          </Button>
        </div>
      )}
    </div>
  )
}

// ProviderErrors names the providers that did not answer, once each, since
// their silence can be why a date is flagged.
function ProviderErrors({ errors }: { errors: ProviderError[] }) {
  const unique = [...new Map(errors.map((error) => [`${error.provider}: ${error.detail}`, error])).keys()]
  if (unique.length === 0) {
    return null
  }
  return <p className="mt-3 text-sm text-muted-foreground">Did not answer: {unique.join("; ")}</p>
}

// download hands the browser text to save as a file.
function download(text: string, name: string) {
  const url = URL.createObjectURL(new Blob([text], { type: "text/csv;charset=utf-8" }))
  const link = document.createElement("a")
  link.href = url
  link.download = name
  link.click()
  // Revoked a moment later: Safari can still be reading it when click returns.
  setTimeout(() => URL.revokeObjectURL(url), 1_000)
}
