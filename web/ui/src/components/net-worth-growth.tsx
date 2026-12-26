import { Bar, BarChart, Cell, Line, LineChart, ReferenceLine, ResponsiveContainer, Tooltip } from "recharts"

import type { Currency } from "@/api"
import { ChartAxes } from "@/components/chart-axes"
import { useFormatAmount, usePrivacy } from "@/components/privacy-provider"
import { compareDecimals } from "@/lib/decimal"
import { formatDate } from "@/lib/dates"
import { amountMask } from "@/lib/money"
import { deltas, drawdown, type NetWorthPoint } from "@/lib/net-worth-series"

// NetWorthGrowth draws how the net worth moved: the change over each
// interval as bars, green for a rise and red for a fall, and the drawdown
// below the running peak as a line.
export function NetWorthGrowth({ points, currency }: { points: NetWorthPoint[]; currency: Currency }) {
  const formatAmount = useFormatAmount()
  const format = (amount: string) => formatAmount(amount, currency.code, currency.precision)
  const changes = deltas(points).map(({ date, delta }) => ({ date, delta: Number(delta), exact: delta }))
  const falls = drawdown(points)
  const drawdowns = points.map((point, n) => ({ date: point.date, fall: falls[n] === undefined ? null : Number(falls[n]), exact: falls[n] }))

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-2">
        <h3 className="font-medium">Change per interval</h3>
        <div className="h-56">
          <ResponsiveContainer width="100%" height="100%">
            <BarChart data={changes} margin={{ top: 8, right: 8, bottom: 0, left: 8 }}>
              <ChartAxes xKey="date" xTick={(date) => formatDate(date, false, undefined, "UTC")} />
              <Tooltip content={<DeltaTooltip format={format} />} cursor={{ fill: "var(--muted)", fillOpacity: 0.3 }} />
              <ReferenceLine y={0} stroke="var(--border)" />
              <Bar dataKey="delta" isAnimationActive={false}>
                {changes.map(({ date, exact }) => (
                  <Cell key={date} fill={compareDecimals(exact, "0") < 0 ? "var(--viz-flow-out)" : "var(--viz-flow-in)"} />
                ))}
              </Bar>
            </BarChart>
          </ResponsiveContainer>
        </div>
      </div>
      <div className="flex flex-col gap-2">
        <h3 className="font-medium">Drawdown from the peak</h3>
        <div className="h-56">
          <ResponsiveContainer width="100%" height="100%">
            <LineChart data={drawdowns} margin={{ top: 8, right: 8, bottom: 0, left: 8 }}>
              <ChartAxes xKey="date" xTick={(date) => formatDate(date, false, undefined, "UTC")} percent />
              <Tooltip content={<DrawdownTooltip />} cursor={{ stroke: "var(--muted-foreground)", strokeDasharray: "3 3" }} />
              <Line dataKey="fall" stroke="var(--viz-flow-out)" strokeWidth={2} dot={false} connectNulls isAnimationActive={false} />
            </LineChart>
          </ResponsiveContainer>
        </div>
      </div>
    </div>
  )
}

// DeltaTooltip shows an interval's exact change, formatted, with a plus on a
// rise; privacy mode skips the sign, since the mask hides which way it went.
function DeltaTooltip({
  format,
  active,
  payload,
}: {
  format: (amount: string) => string
  active?: boolean
  payload?: { payload: { date: string; exact: string } }[]
}) {
  const { hidden } = usePrivacy()
  if (!active || !payload?.length) return null
  const { date, exact } = payload[0].payload
  const shown = hidden || compareDecimals(exact, "0") < 0 ? format(exact) : `+${format(exact)}`
  return (
    <div className="rounded-md border bg-popover px-3 py-2 text-sm text-popover-foreground shadow-md">
      <p className="font-medium">{formatDate(date, false, undefined, "UTC")}</p>
      <p className="tabular-nums">{shown}</p>
    </div>
  )
}

// DrawdownTooltip shows a date's drawdown; privacy mode masks it, since the
// mask hides which way it went.
function DrawdownTooltip({ active, payload }: { active?: boolean; payload?: { payload: { date: string; exact: string | undefined } }[] }) {
  const { hidden } = usePrivacy()
  if (!active || !payload?.length) return null
  const { date, exact } = payload[0].payload
  return (
    <div className="rounded-md border bg-popover px-3 py-2 text-sm text-popover-foreground shadow-md">
      <p className="font-medium">{formatDate(date, false, undefined, "UTC")}</p>
      <p className="tabular-nums">{exact === undefined ? "—" : hidden ? `${amountMask}%` : `${exact}%`}</p>
    </div>
  )
}
