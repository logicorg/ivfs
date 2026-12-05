import { useId, useState, type ReactElement, type SVGProps } from "react"
import { Layer, Rectangle, ResponsiveContainer, Sankey } from "recharts"
import type { LinkProps, NodeProps } from "recharts/types/chart/Sankey"

import { sankeyData, type CashflowNode, type CurrencyCashflow } from "@/lib/cashflow"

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
// The share of the width the labels may take before they give way to the
// chart; past it, as on a phone, the flows would be squeezed into a sliver.
const maxLabelShare = 0.5

// CashflowChart draws a currency's cashflow as a Sankey: where the money came
// from on the left, where it went on the right.
export function CashflowChart({ cashflow, format }: { cashflow: CurrencyCashflow; format: (amount: string) => string }) {
  const data = sankeyData(cashflow)
  const middle = cashflow.sources.length
  const sideOf = (index: number) => (index < middle ? "source" : index === middle ? "currency" : "target")
  // Gradient ids must be unique on the page and valid in url(#...).
  const gradientId = useId().replace(/[^a-zA-Z0-9_-]/g, "")
  // The taller side sets the height, so every node keeps room for its label.
  const height = Math.max(240, (nodeGap + 12) * Math.max(cashflow.sources.length, cashflow.targets.length))
  const [width, setWidth] = useState(0)
  // The node whose label shows in the caption while the labels are hidden.
  const [active, setActive] = useState<number | null>(null)

  // Each side's margin fits its longest label.
  const labelWidth = (nodes: CashflowNode[]) =>
    Math.min(240, 16 + 7 * Math.max(0, ...nodes.map((n) => n.name.length + format(n.amount).length + 1)))
  const left = labelWidth(cashflow.sources)
  const right = labelWidth(cashflow.targets)
  const compact = width > 0 && left + right > width * maxLabelShare
  // Mouse hover and touch taps both land here: a tap fires mouseenter then click.
  const focus = (index: number) => ({
    onMouseEnter: () => setActive(index),
    onMouseLeave: () => setActive(null),
    onClick: () => setActive(index),
    style: { cursor: "pointer" },
  })

  const node = ({ x, y, width, height: nodeHeight, index, payload }: NodeProps) => {
    const cashflowNode = payload as unknown as CashflowNode
    const side = sideOf(index)
    const drawn = Math.max(nodeHeight, minNodeHeight)
    const textX = side === "source" ? x - 8 : x + width + 8
    return (
      <Layer key={`node-${index}`} {...(compact && side !== "currency" ? focus(index) : {})}>
        <Rectangle
          x={x}
          y={y + (nodeHeight - drawn) / 2}
          width={width}
          height={drawn}
          radius={2}
          fill={nodeColor(cashflowNode, side)}
        />
        {!compact && side !== "currency" && (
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
    const outerIndex = inbound ? data.links[index].source : data.links[index].target
    const outer = (inbound ? payload.source : payload.target) as unknown as CashflowNode
    const color = nodeColor(outer, inbound ? "source" : "target")
    const id = `${gradientId}-link-${index}`
    return (
      <Layer key={`link-${index}`} {...(compact ? focus(outerIndex) : {})}>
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
          className={
            compact && active !== null
              ? `transition-opacity ${active === outerIndex ? "opacity-100" : "opacity-40"}`
              : "transition-opacity hover:opacity-100 opacity-80"
          }
        />
      </Layer>
    ) as unknown as ReactElement<SVGProps<SVGPathElement>>
  }

  const shown = active === null ? null : data.nodes[active]
  return (
    <div>
      {compact && (
        <p className="h-5 text-xs" aria-live="polite">
          {shown ? (
            <>
              <span className="font-medium">{shown.name}</span>
              <span className="text-muted-foreground ml-1.5">{format(shown.amount)}</span>
            </>
          ) : (
            <span className="text-muted-foreground">Tap a flow to see it</span>
          )}
        </p>
      )}
      <div style={{ height }}>
        <ResponsiveContainer width="100%" height="100%" onResize={(w) => setWidth(w)}>
          <Sankey
            data={data}
            node={node}
            link={link}
            sort={false}
            nodePadding={nodeGap}
            nodeWidth={8}
            margin={compact ? { top: 8, right: 8, bottom: 8, left: 8 } : { top: 8, right, bottom: 8, left }}
          />
        </ResponsiveContainer>
      </div>
    </div>
  )
}
