import { CartesianGrid, XAxis, YAxis } from "recharts"

import { usePrivacy } from "@/components/privacy-provider"

// ChartAxes are the axes shared by the line and bar charts: the categories
// along the bottom, the values on the side, compact and, in privacy mode,
// dropped, since a tick of "****" says nothing. Numbers only place the ticks;
// every figure shown elsewhere is formatted from the exact strings.
export function ChartAxes({ xKey, xTick, percent = false }: { xKey: string; xTick: (value: string) => string; percent?: boolean }) {
  const { hidden } = usePrivacy()
  const compact = new Intl.NumberFormat(undefined, { notation: "compact", maximumFractionDigits: 1 })
  return (
    <>
      <CartesianGrid stroke="var(--border)" strokeDasharray="3 3" vertical={false} />
      <XAxis
        dataKey={xKey}
        tickFormatter={(value) => xTick(String(value))}
        tick={{ fill: "var(--muted-foreground)", fontSize: 12 }}
        stroke="var(--border)"
        minTickGap={24}
      />
      <YAxis
        tickFormatter={(value: number) => (percent ? `${compact.format(value)}%` : compact.format(value))}
        tick={hidden ? false : { fill: "var(--muted-foreground)", fontSize: 12 }}
        stroke="var(--border)"
        width={percent ? 64 : 56}
      />
    </>
  )
}
