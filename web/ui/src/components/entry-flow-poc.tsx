import { motion } from "motion/react"
import { ArrowDown } from "lucide-react"

// --- Types ---

type FlowNodeData = {
  name: string
  institutionName?: string
  badge?: string
}

type FlowDemoProps = {
  title: string
  sources: FlowNodeData[]
  targets: FlowNodeData[]
  amount: string
  currency: string
}

// --- Animated vertical flow connector ---
// Draws an SVG path from source to target with a Motion pathLength draw-on,
// then loops a CSS dash flow for the "money moving" effect.

function FlowConnector({ amount, currency, targetCount }: { amount: string; currency: string; targetCount: number }) {
  const height = targetCount > 1 ? 60 + (targetCount - 1) * 48 : 60
  const midY = 30

  return (
    <div className="relative flex flex-col items-center" style={{ height }}>
      <svg
        width="2"
        height={height}
        viewBox={`0 0 2 ${height}`}
        className="absolute inset-0 left-1/2 -translate-x-1/2"
        style={{ overflow: "visible" }}
      >
        {/* Main vertical line */}
        <motion.line
          x1="1"
          y1="0"
          x2="1"
          y2={targetCount > 1 ? midY : height - 8}
          stroke="var(--muted-foreground)"
          strokeWidth="1.5"
          strokeLinecap="round"
          initial={{ pathLength: 0, opacity: 0 }}
          animate={{ pathLength: 1, opacity: 1 }}
          transition={{ duration: 0.4, ease: "easeOut" }}
        />
        {/* Branch lines for split targets */}
        {targetCount > 1 &&
          Array.from({ length: targetCount }).map((_, i) => {
            const y = midY + 20 + i * 48
            return (
              <motion.path
                key={i}
                d={`M 1 ${midY} Q 1 ${y - 10}, ${i % 2 === 0 ? -40 : 40} ${y - 10} L ${i % 2 === 0 ? -40 : 40} ${y}`}
                stroke="var(--muted-foreground)"
                strokeWidth="1.5"
                strokeLinecap="round"
                fill="none"
                initial={{ pathLength: 0, opacity: 0 }}
                animate={{ pathLength: 1, opacity: 1 }}
                transition={{ duration: 0.4, delay: 0.2 + i * 0.1, ease: "easeOut" }}
              />
            )
          })}
        {/* Animated flowing dash overlay */}
        <motion.line
          x1="1"
          y1="0"
          x2="1"
          y2={targetCount > 1 ? midY : height - 8}
          stroke="var(--viz-flow-in)"
          strokeWidth="1.5"
          strokeLinecap="round"
          strokeDasharray="6 6"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          transition={{ delay: 0.5 }}
          style={{
            animation: "flow-dash 0.8s linear infinite",
          }}
        />
      </svg>
      {/* Amount label */}
      <motion.div
        className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 z-10"
        initial={{ scale: 0, opacity: 0 }}
        animate={{ scale: 1, opacity: 1 }}
        transition={{ type: "spring", stiffness: 400, damping: 25, delay: 0.3 }}
      >
        <span className="rounded-full bg-background border px-2.5 py-0.5 text-xs font-medium tabular-nums whitespace-nowrap shadow-sm">
          {amount} {currency}
        </span>
      </motion.div>
      {/* Arrow head */}
      <motion.div
        className="absolute bottom-0 left-1/2 -translate-x-1/2"
        initial={{ y: -10, opacity: 0 }}
        animate={{ y: 0, opacity: 1 }}
        transition={{ type: "spring", stiffness: 400, damping: 25, delay: 0.5 }}
      >
        <ArrowDown className="h-4 w-4 text-muted-foreground" />
      </motion.div>
    </div>
  )
}

// --- Flow node card ---

function FlowNodeCard({ node, index, side }: { node: FlowNodeData; index: number; side: "source" | "target" }) {
  return (
    <motion.div
      className="rounded-lg border bg-card px-4 py-2.5 shadow-sm"
      initial={{ opacity: 0, y: side === "source" ? -16 : 16, scale: 0.95 }}
      animate={{ opacity: 1, y: 0, scale: 1 }}
      transition={
        side === "source"
          ? { type: "spring", stiffness: 400, damping: 30, delay: index * 0.08 }
          : { type: "spring", stiffness: 400, damping: 30, delay: 0.4 + index * 0.08 }
      }
    >
      <div className="flex items-center gap-2">
        <span className="font-medium text-sm leading-tight">{node.name}</span>
        {node.badge && (
          <span className="rounded-full bg-secondary px-2 py-0.5 text-xs text-secondary-foreground">{node.badge}</span>
        )}
      </div>
      {node.institutionName && (
        <div className="text-xs text-muted-foreground italic leading-tight mt-0.5">{node.institutionName}</div>
      )}
    </motion.div>
  )
}

// --- Demo block for one transaction type ---

function FlowDemo({ title, sources, targets, amount, currency }: FlowDemoProps) {
  return (
    <div className="flex flex-col gap-3 rounded-xl border bg-muted/30 p-5">
      <h3 className="text-sm font-semibold text-muted-foreground uppercase tracking-wide">{title}</h3>
      <div className="flex flex-col items-center gap-0">
        {/* Sources */}
        <div className="flex flex-col gap-2 w-full max-w-xs">
          {sources.map((node, i) => (
            <FlowNodeCard key={i} node={node} index={i} side="source" />
          ))}
        </div>

        {/* Connector */}
        <FlowConnector amount={amount} currency={currency} targetCount={targets.length} />

        {/* Targets */}
        <div className="flex flex-col gap-2 w-full max-w-xs">
          {targets.map((node, i) => (
            <FlowNodeCard key={i} node={node} index={i} side="target" />
          ))}
        </div>
      </div>
    </div>
  )
}

// --- PoC page ---

export function EntryFlowPoc() {
  return (
    <div className="mx-auto max-w-2xl p-6">
      <style>{`
        @keyframes flow-dash {
          to { stroke-dashoffset: -12; }
        }
        @media (prefers-reduced-motion: reduce) {
          .flow-dash { animation: none; }
        }
      `}</style>

      <div className="mb-8">
        <h1 className="text-2xl font-semibold">Entry Flow Diagram — Motion PoC</h1>
        <p className="text-muted-foreground mt-1">
          Vertical mobile-friendly layout with spring animations, SVG path draw-on, and flowing dash connectors.
        </p>
      </div>

      <div className="grid gap-6 sm:grid-cols-2">
        {/* Simple transfer */}
        <FlowDemo
          title="Transfer"
          sources={[{ name: "Everyday", institutionName: "Bank A" }]}
          targets={[{ name: "Savings", institutionName: "Bank B" }]}
          amount="50,00"
          currency="€"
        />

        {/* Simple expense */}
        <FlowDemo
          title="Expense"
          sources={[{ name: "Everyday", institutionName: "Bank A" }]}
          targets={[{ name: "Groceries" }]}
          amount="12,50"
          currency="€"
        />

        {/* Income with counterparty */}
        <FlowDemo
          title="Income"
          sources={[{ name: "Salary", institutionName: "ACME Corp" }]}
          targets={[{ name: "Everyday", institutionName: "Bank A" }]}
          amount="3 000,00"
          currency="€"
        />

        {/* Split expense */}
        <FlowDemo
          title="Split expense"
          sources={[{ name: "Everyday", institutionName: "Bank A" }]}
          targets={[{ name: "Groceries" }, { name: "Restaurants" }, { name: "Transport" }]}
          amount="85,00"
          currency="€"
        />

        {/* Joint account - owned by me */}
        <FlowDemo
          title="Joint — yours"
          sources={[{ name: "Joint Account", institutionName: "Bank A", badge: "yours" }]}
          targets={[{ name: "Groceries" }]}
          amount="40,00"
          currency="€"
        />

        {/* Joint account - co-owner */}
        <FlowDemo
          title="Joint — co-owner"
          sources={[{ name: "Joint Account", institutionName: "Bank A" }]}
          targets={[{ name: "Anna's share", badge: "Anna" }]}
          amount="40,00"
          currency="€"
        />

        {/* Cash (no institution) */}
        <FlowDemo
          title="Cash expense"
          sources={[{ name: "Wallet" }]}
          targets={[{ name: "Coffee" }]}
          amount="4,50"
          currency="€"
        />

        {/* Expense with counterparty */}
        <FlowDemo
          title="Expense + counterparty"
          sources={[{ name: "Everyday", institutionName: "Bank A" }]}
          targets={[{ name: "Groceries", institutionName: "Carrefour" }]}
          amount="62,30"
          currency="€"
        />
      </div>
    </div>
  )
}
