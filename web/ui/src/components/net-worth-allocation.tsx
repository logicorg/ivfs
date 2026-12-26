import { Cell, Pie, PieChart, ResponsiveContainer, Tooltip } from "recharts"

import type { Currency } from "@/api"
import { useFormatAmount, usePrivacy } from "@/components/privacy-provider"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { compareDecimals, negate, percentOf } from "@/lib/decimal"
import { amountMask } from "@/lib/money"
import type { Allocation } from "@/lib/net-worth-series"

// NetWorthAllocation shows what the net worth at a date is made of: a donut
// of balances, investments and liabilities, and each held asset's share of
// the investments.
export function NetWorthAllocation({ allocation, currency }: { allocation: Allocation; currency: Currency }) {
  const formatAmount = useFormatAmount()
  const format = (amount: string) => formatAmount(amount, currency.code, currency.precision)
  // Liabilities are owed, so the donut shows what is there as a share of the
  // whole, with the sign kept for the figure.
  const parts = [
    { label: "Balances", amount: allocation.balances, color: "var(--viz-balances)" },
    { label: "Investments", amount: allocation.investments, color: "var(--viz-investments)" },
    { label: "Liabilities", amount: negate(allocation.liabilities), color: "var(--viz-liabilities)" },
  ].filter(({ amount }) => compareDecimals(amount, "0") > 0)
  const pie = parts.map(({ label, amount, color }) => ({ label, value: Number(amount), amount, color }))

  return (
    <div className="flex flex-col gap-6 lg:flex-row">
      <div className="relative h-64 w-full max-w-sm">
        <ResponsiveContainer width="100%" height="100%">
          <PieChart>
            <Tooltip content={<AllocationTooltip format={format} />} />
            <Pie data={pie} dataKey="value" nameKey="label" innerRadius="55%" outerRadius="80%" isAnimationActive={false}>
              {pie.map(({ label, color }) => (
                <Cell key={label} fill={color} />
              ))}
            </Pie>
          </PieChart>
        </ResponsiveContainer>
        <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center">
          <span className="text-sm text-muted-foreground">Net worth</span>
          <span className="text-xl font-semibold tabular-nums">{format(allocation.netWorth)}</span>
        </div>
      </div>
      <div className="flex flex-1 flex-col gap-3">
        <ul className="flex flex-wrap gap-4 text-sm text-muted-foreground">
          {parts.map(({ label, color }) => (
            <li key={label} className="flex items-center gap-2">
              <span className="size-3 rounded-sm" style={{ background: color }} />
              {label}
            </li>
          ))}
        </ul>
        {allocation.assets.length === 0 ? (
          <p className="text-muted-foreground">Nothing is invested at this date.</p>
        ) : (
          <div className="overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Asset</TableHead>
                  <TableHead className="text-right">Value</TableHead>
                  <TableHead className="text-right">Share of investments</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {allocation.assets.map((asset) => (
                  <AssetRow key={asset.assetId} asset={asset} investments={allocation.investments} format={format} />
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </div>
    </div>
  )
}

function AssetRow({
  asset,
  investments,
  format,
}: {
  asset: Allocation["assets"][number]
  investments: string
  format: (amount: string) => string
}) {
  const { hidden } = usePrivacy()
  const share = percentOf(asset.value, investments, 1)
  return (
    <TableRow>
      <TableCell>{asset.name}</TableCell>
      <TableCell className="text-right tabular-nums">{format(asset.value)}</TableCell>
      <TableCell className="text-right tabular-nums">{share === undefined ? "—" : hidden ? `${amountMask}%` : `${share}%`}</TableCell>
    </TableRow>
  )
}

// AllocationTooltip shows a donut slice's exact amount, formatted, with its
// sign kept for liabilities.
function AllocationTooltip({
  format,
  active,
  payload,
}: {
  format: (amount: string) => string
  active?: boolean
  payload?: { payload: { label: string; amount: string } }[]
}) {
  if (!active || !payload?.length) return null
  const { label, amount } = payload[0].payload
  return (
    <div className="rounded-md border bg-popover px-3 py-2 text-sm text-popover-foreground shadow-md">
      <p className="text-muted-foreground">{label}</p>
      <p className="tabular-nums">{format(label === "Liabilities" ? negate(amount) : amount)}</p>
    </div>
  )
}
