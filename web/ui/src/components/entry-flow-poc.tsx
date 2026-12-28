import { motion } from "motion/react"
import {
  ArrowDown,
  Briefcase,
  Bus,
  Coffee,
  CreditCard,
  Landmark,
  ShoppingCart,
  Users,
  UtensilsCrossed,
  Wallet,
  type LucideIcon,
} from "lucide-react"

// --- Types ---

type NodeKind = "bank" | "cash" | "card" | "category" | "income" | "joint" | "counterparty"

type FlowNodeData = {
  name: string
  institutionName?: string
  badge?: string
  kind: NodeKind
  icon?: LucideIcon
  amount?: string
}

type FlowDemoProps = {
  title: string
  sources: FlowNodeData[]
  targets: FlowNodeData[]
  amount: string
  currency: string
}

// --- Icon mapping ---

const kindIcons: Record<NodeKind, LucideIcon> = {
  bank: Landmark,
  cash: Wallet,
  card: CreditCard,
  category: ShoppingCart,
  income: Briefcase,
  joint: Users,
  counterparty: Briefcase,
}

const kindColors: Record<NodeKind, string> = {
  bank: "var(--viz-balances)",
  cash: "var(--viz-flow-kept)",
  card: "var(--viz-liabilities)",
  category: "var(--viz-flow-out)",
  income: "var(--viz-flow-in)",
  joint: "var(--viz-investments)",
  counterparty: "var(--muted-foreground)",
}

// --- Node icon badge ---

function NodeIcon({ node }: { node: FlowNodeData }) {
  const Icon = node.icon ?? kindIcons[node.kind]
  const color = kindColors[node.kind]
  return (
    <div
      className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg"
      style={{ backgroundColor: `color-mix(in srgb, ${color} 15%, transparent)` }}
    >
      <Icon className="h-4 w-4" style={{ color }} />
    </div>
  )
}

// --- Institution avatar (initials in a colored circle) ---

function InstitutionAvatar({ name }: { name: string }) {
  const initials = name
    .split(" ")
    .map((w) => w[0])
    .join("")
    .slice(0, 2)
    .toUpperCase()
  // Deterministic hue from the name
  const hue = name.split("").reduce((acc, c) => acc + c.charCodeAt(0), 0) % 360
  return (
    <div
      className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-[9px] font-bold text-white"
      style={{ backgroundColor: `oklch(0.6 0.15 ${hue})` }}
    >
      {initials}
    </div>
  )
}

// --- Animated vertical flow connector ---
// Single target: straight vertical line with draw-on + flowing dash.
// Multiple targets: vertical trunk with short horizontal branches to each target.

function FlowConnector({
  amount,
  currency,
  targets,
}: {
  amount: string
  currency: string
  targets: FlowNodeData[]
}) {
  const isSplit = targets.length > 1
  const rowHeight = 56
  const trunkTop = 20
  const trunkBottom = isSplit ? trunkTop + 20 : 40
  const totalHeight = isSplit ? trunkBottom + targets.length * rowHeight : 64

  return (
    <div className="relative w-full" style={{ height: totalHeight }}>
      <svg
        className="absolute inset-0"
        width="100%"
        height={totalHeight}
        style={{ overflow: "visible" }}
      >
        {/* Main trunk line */}
        <motion.line
          x1="50%"
          y1="0"
          x2="50%"
          y2={isSplit ? trunkBottom : totalHeight - 8}
          stroke="var(--muted-foreground)"
          strokeWidth="1.5"
          strokeLinecap="round"
          initial={{ pathLength: 0, opacity: 0 }}
          animate={{ pathLength: 1, opacity: 1 }}
          transition={{ duration: 0.4, ease: "easeOut" }}
        />

        {/* Flowing dash overlay on trunk */}
        <motion.line
          x1="50%"
          y1="0"
          x2="50%"
          y2={isSplit ? trunkBottom : totalHeight - 8}
          stroke="var(--viz-flow-in)"
          strokeWidth="1.5"
          strokeLinecap="round"
          strokeDasharray="6 6"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          transition={{ delay: 0.5 }}
          style={{ animation: "flow-dash 0.8s linear infinite" }}
        />

        {/* Branch lines for split targets */}
        {isSplit &&
          targets.map((_, i) => {
            const branchY = trunkBottom + i * rowHeight + rowHeight / 2
            return (
              <g key={i}>
                {/* Vertical trunk segment to this branch */}
                {i > 0 && (
                  <motion.line
                    x1="50%"
                    y1={trunkBottom + (i - 1) * rowHeight + rowHeight / 2}
                    x2="50%"
                    y2={branchY}
                    stroke="var(--muted-foreground)"
                    strokeWidth="1.5"
                    strokeLinecap="round"
                    initial={{ pathLength: 0, opacity: 0 }}
                    animate={{ pathLength: 1, opacity: 1 }}
                    transition={{ duration: 0.3, delay: 0.3 + i * 0.1 }}
                  />
                )}
                {/* Horizontal branch to the target card */}
                <motion.path
                  d={`M 50% ${branchY} L calc(50% - 24px) ${branchY}`}
                  stroke="var(--muted-foreground)"
                  strokeWidth="1.5"
                  strokeLinecap="round"
                  fill="none"
                  initial={{ pathLength: 0, opacity: 0 }}
                  animate={{ pathLength: 1, opacity: 1 }}
                  transition={{ duration: 0.3, delay: 0.3 + i * 0.1 }}
                />
                {/* Flowing dash on branch */}
                <motion.path
                  d={`M 50% ${branchY} L calc(50% - 24px) ${branchY}`}
                  stroke="var(--viz-flow-in)"
                  strokeWidth="1.5"
                  strokeLinecap="round"
                  strokeDasharray="4 4"
                  fill="none"
                  initial={{ opacity: 0 }}
                  animate={{ opacity: 1 }}
                  transition={{ delay: 0.6 + i * 0.1 }}
                  style={{ animation: "flow-dash 0.6s linear infinite" }}
                />
              </g>
            )
          })}
      </svg>

      {/* Amount label on the trunk */}
      <motion.div
        className="absolute left-1/2 z-10 -translate-x-1/2"
        style={{ top: isSplit ? trunkTop : "50%", transform: "translate(-50%, -50%)" }}
        initial={{ scale: 0, opacity: 0 }}
        animate={{ scale: 1, opacity: 1 }}
        transition={{ type: "spring", stiffness: 400, damping: 25, delay: 0.3 }}
      >
        <span className="rounded-full border bg-background px-2.5 py-0.5 text-xs font-medium tabular-nums whitespace-nowrap shadow-sm">
          {amount} {currency}
          {isSplit && <span className="ml-1 text-muted-foreground">total</span>}
        </span>
      </motion.div>

      {/* Arrow head for single target */}
      {!isSplit && (
        <motion.div
          className="absolute bottom-0 left-1/2 -translate-x-1/2"
          initial={{ y: -10, opacity: 0 }}
          animate={{ y: 0, opacity: 1 }}
          transition={{ type: "spring", stiffness: 400, damping: 25, delay: 0.5 }}
        >
          <ArrowDown className="h-4 w-4 text-muted-foreground" />
        </motion.div>
      )}
    </div>
  )
}

// --- Flow node card ---

function FlowNodeCard({
  node,
  index,
  side,
}: {
  node: FlowNodeData
  index: number
  side: "source" | "target"
}) {
  return (
    <motion.div
      className="relative flex items-center gap-3 rounded-xl border bg-card py-2.5 pr-4 pl-3 shadow-sm"
      style={{
        borderLeftColor: kindColors[node.kind],
        borderLeftWidth: "3px",
      }}
      initial={{ opacity: 0, y: side === "source" ? -16 : 16, scale: 0.95 }}
      animate={{ opacity: 1, y: 0, scale: 1 }}
      transition={{
        type: "spring",
        stiffness: 400,
        damping: 30,
        delay: side === "source" ? index * 0.08 : 0.4 + index * 0.08,
      }}
    >
      <NodeIcon node={node} />
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <span className="truncate text-sm font-medium leading-tight">{node.name}</span>
          {node.badge && (
            <span className="shrink-0 rounded-full bg-secondary px-2 py-0.5 text-xs text-secondary-foreground">
              {node.badge}
            </span>
          )}
        </div>
        {node.institutionName && (
          <div className="mt-0.5 flex items-center gap-1.5">
            <InstitutionAvatar name={node.institutionName} />
            <span className="truncate text-xs text-muted-foreground italic leading-tight">
              {node.institutionName}
            </span>
          </div>
        )}
      </div>
      {node.amount && (
        <span className="shrink-0 text-sm font-medium tabular-nums text-muted-foreground">
          {node.amount}
        </span>
      )}
    </motion.div>
  )
}

// --- Demo block for one transaction type ---

function FlowDemo({ title, sources, targets, amount, currency }: FlowDemoProps) {
  const isSplit = targets.length > 1

  return (
    <div className="flex flex-col gap-3 rounded-xl border bg-muted/30 p-5">
      <h3 className="text-sm font-semibold text-muted-foreground uppercase tracking-wide">{title}</h3>
      <div className="flex flex-col items-center">
        {/* Sources */}
        <div className="flex w-full max-w-xs flex-col gap-2">
          {sources.map((node, i) => (
            <FlowNodeCard key={i} node={node} index={i} side="source" />
          ))}
        </div>

        {/* Connector */}
        <FlowConnector amount={amount} currency={currency} targets={targets} />

        {/* Targets */}
        {isSplit ? (
          <div className="flex w-full max-w-xs flex-col" style={{ gap: 0 }}>
            {targets.map((node, i) => (
              <div key={i} style={{ height: 56 }} className="flex items-center">
                <FlowNodeCard node={node} index={i} side="target" />
              </div>
            ))}
          </div>
        ) : (
          <div className="flex w-full max-w-xs flex-col gap-2">
            {targets.map((node, i) => (
              <FlowNodeCard key={i} node={node} index={i} side="target" />
            ))}
          </div>
        )}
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
        <h1 className="text-2xl font-semibold">Entry Flow Diagram — Motion PoC v2</h1>
        <p className="mt-1 text-muted-foreground">
          Vertical layout with icons, institution avatars, trunk-and-branch splits, and spring animations.
        </p>
      </div>

      <div className="grid gap-6 sm:grid-cols-2">
        {/* Simple transfer */}
        <FlowDemo
          title="Transfer"
          sources={[{ name: "Everyday", institutionName: "Bank A", kind: "bank" }]}
          targets={[{ name: "Savings", institutionName: "Bank B", kind: "bank" }]}
          amount="50,00"
          currency="€"
        />

        {/* Simple expense */}
        <FlowDemo
          title="Expense"
          sources={[{ name: "Everyday", institutionName: "Bank A", kind: "bank" }]}
          targets={[{ name: "Groceries", kind: "category", icon: ShoppingCart }]}
          amount="12,50"
          currency="€"
        />

        {/* Income with counterparty */}
        <FlowDemo
          title="Income"
          sources={[{ name: "Salary", institutionName: "ACME Corp", kind: "income", icon: Briefcase }]}
          targets={[{ name: "Everyday", institutionName: "Bank A", kind: "bank" }]}
          amount="3 000,00"
          currency="€"
        />

        {/* Split expense — trunk and branch */}
        <FlowDemo
          title="Split expense"
          sources={[{ name: "Everyday", institutionName: "Bank A", kind: "bank" }]}
          targets={[
            { name: "Groceries", kind: "category", icon: ShoppingCart, amount: "30,00 €" },
            { name: "Restaurants", kind: "category", icon: UtensilsCrossed, amount: "35,00 €" },
            { name: "Transport", kind: "category", icon: Bus, amount: "20,00 €" },
          ]}
          amount="85,00"
          currency="€"
        />

        {/* Joint account - owned by me */}
        <FlowDemo
          title="Joint — yours"
          sources={[{ name: "Joint Account", institutionName: "Bank A", kind: "joint", badge: "yours" }]}
          targets={[{ name: "Groceries", kind: "category", icon: ShoppingCart }]}
          amount="40,00"
          currency="€"
        />

        {/* Joint account - co-owner */}
        <FlowDemo
          title="Joint — co-owner"
          sources={[{ name: "Joint Account", institutionName: "Bank A", kind: "joint" }]}
          targets={[{ name: "Anna's share", kind: "joint", badge: "Anna" }]}
          amount="40,00"
          currency="€"
        />

        {/* Cash (no institution) */}
        <FlowDemo
          title="Cash expense"
          sources={[{ name: "Wallet", kind: "cash" }]}
          targets={[{ name: "Coffee", kind: "category", icon: Coffee }]}
          amount="4,50"
          currency="€"
        />

        {/* Expense with counterparty */}
        <FlowDemo
          title="Expense + counterparty"
          sources={[{ name: "Everyday", institutionName: "Bank A", kind: "bank" }]}
          targets={[{ name: "Groceries", institutionName: "Carrefour", kind: "category", icon: ShoppingCart }]}
          amount="62,30"
          currency="€"
        />

        {/* Card payment */}
        <FlowDemo
          title="Card payment"
          sources={[{ name: "Credit Card", institutionName: "Bank A", kind: "card" }]}
          targets={[{ name: "Restaurants", kind: "category", icon: UtensilsCrossed }]}
          amount="28,00"
          currency="€"
        />

        {/* Multi-currency transfer */}
        <FlowDemo
          title="Exchange"
          sources={[{ name: "Everyday", institutionName: "Bank A", kind: "bank" }]}
          targets={[{ name: "Savings USD", institutionName: "Bank B", kind: "bank" }]}
          amount="100,00 € → 92,00 $"
          currency=""
        />
      </div>
    </div>
  )
}
