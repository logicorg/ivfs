import { Link } from "@tanstack/react-router"
import {
  ArrowDownLeft,
  ArrowLeftRight,
  ArrowUpRight,
  ChartLine,
  Coins,
  Gem,
  LayoutDashboard,
  ReceiptText,
  Tag,
  Tags,
  TrendingUp,
  Users,
  Wallet,
  Split,
  type LucideIcon,
} from "lucide-react"

import {
  Sidebar,
  SidebarContent,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar"

import logoDark from "@/assets/brand/logo-dark.svg"
import logoLight from "@/assets/brand/logo-light.svg"

// The screens, in the order the sidebar lists them. Each later batch adds
// its own. Settings, system status, and signing out live in the user menu
// instead.
const screens = [
  { to: "/", label: "Overview", icon: LayoutDashboard },
  { to: "/net-worth", label: "Net worth", icon: TrendingUp },
  { to: "/cashflow", label: "Cashflow", icon: Split },
  { to: "/transactions", label: "Transactions", icon: ReceiptText },
  { to: "/accounts", label: "Accounts", icon: Wallet },
  { to: "/investments", label: "Investments", icon: ChartLine },
  { to: "/assets", label: "Assets", icon: Gem },
  { to: "/categories", label: "Categories", icon: Tags },
  { to: "/tags", label: "Tags", icon: Tag },
  { to: "/counterparties", label: "Counterparties", icon: Users },
  { to: "/currencies", label: "Currencies", icon: Coins },
] as const

// The transactions recorded most often, one page each, so they are a click
// away from any screen.
const recordings = [
  { to: "/record/expense", label: "Expense", icon: ArrowUpRight },
  { to: "/record/income", label: "Income", icon: ArrowDownLeft },
  { to: "/record/transfer", label: "Transfer", icon: ArrowLeftRight },
] as const

export function AppSidebar() {
  return (
    <Sidebar>
      {/* The theme is a class on <html>, not the system setting, so the
          variant is picked with dark: rather than a <picture> media query. */}
      <SidebarHeader className="px-4 py-3">
        <img src={logoLight} alt="ivfs" className="h-7 w-fit dark:hidden" />
        <img src={logoDark} alt="ivfs" className="hidden h-7 w-fit dark:block" />
      </SidebarHeader>
      <SidebarContent>
        <SidebarGroup>
          <SidebarGroupContent>
            <ScreenLinks links={screens} />
          </SidebarGroupContent>
        </SidebarGroup>
        <SidebarGroup>
          <SidebarGroupLabel>Record</SidebarGroupLabel>
          <SidebarGroupContent>
            <ScreenLinks links={recordings} />
          </SidebarGroupContent>
        </SidebarGroup>
      </SidebarContent>
    </Sidebar>
  )
}

type ScreenLink = (typeof screens)[number]["to"] | (typeof recordings)[number]["to"]

function ScreenLinks({ links }: { links: readonly { to: ScreenLink; label: string; icon: LucideIcon }[] }) {
  return (
    <SidebarMenu>
      {links.map(({ to, label, icon: Icon }) => (
        <SidebarMenuItem key={to}>
          <SidebarMenuButton asChild tooltip={label}>
            <Link to={to} activeProps={{ "data-active": true }}>
              <Icon />
              <span>{label}</span>
            </Link>
          </SidebarMenuButton>
        </SidebarMenuItem>
      ))}
    </SidebarMenu>
  )
}
