import type { ListJournalEntriesData } from "@/api"

import { localDate } from "./dates"

// TransactionsQuery is what the transactions page asks the API for.
export type TransactionsQuery = NonNullable<ListJournalEntriesData["query"]>

// A Flow is what an entry does with money: an expense, an income or a
// transfer.
export type Flow = NonNullable<TransactionsQuery["flow"]>

export const flows: { value: Flow; label: string }[] = [
  { value: "expense", label: "Expense" },
  { value: "income", label: "Income" },
  { value: "transfer", label: "Transfer" },
]

// TransactionsSearch is the transactions page's filters and the entry open in
// its sheet, kept in the URL. from and to are local dates, such as
// "2026-12-31", both included; with neither, the current month is shown.
export type TransactionsSearch = {
  from?: string
  to?: string
  q?: string
  tagId?: number[]
  category?: number
  flow?: Flow
  entry?: number
}

// transactionsSearch keeps the filters of search that are well formed and
// drops the rest, so a hand-edited URL shows a page rather than an error.
// Every key is returned, a dropped one as undefined: the router lays the
// result over the raw search, so a key left out would keep its raw value.
export function transactionsSearch(search: Record<string, unknown>): TransactionsSearch {
  // The router JSON-parses search values, so a search for "2026" arrives as a
  // number, and a single tag may arrive as one rather than in a list.
  const q = typeof search.q === "number" ? String(search.q) : search.q
  const tagIds = (Array.isArray(search.tagId) ? search.tagId : [search.tagId]).filter(isId)
  return {
    from: isDate(search.from) ? search.from : undefined,
    to: isDate(search.to) ? search.to : undefined,
    q: typeof q === "string" && q.trim() !== "" ? q : undefined,
    tagId: tagIds.length > 0 ? [...new Set(tagIds)] : undefined,
    category: isId(search.category) ? search.category : undefined,
    flow: flows.find(({ value }) => value === search.flow)?.value,
    entry: isId(search.entry) ? search.entry : undefined,
  }
}

// shownDates is the range of local dates the page lists, both included: the
// one in search, or the month of now when search names neither end. An end
// left out of a range that names the other is open.
export function shownDates(search: TransactionsSearch, now: Date): { from?: string; to?: string } {
  if (search.from === undefined && search.to === undefined) {
    return {
      from: localDate(new Date(now.getFullYear(), now.getMonth(), 1)),
      to: localDate(new Date(now.getFullYear(), now.getMonth() + 1, 0)),
    }
  }
  return { from: search.from, to: search.to }
}

// transactionsQuery is the API query for one page of the entries search
// filters, newest first. The API takes a half-open range of instants, so the
// last date ends at the start of the next day, in the reader's time zone.
export function transactionsQuery(search: TransactionsSearch, now: Date, limit: number): TransactionsQuery {
  const { from, to } = shownDates(search, now)
  const q = search.q?.trim()
  return {
    ...(from ? { from: startOfDate(from, 0) } : {}),
    ...(to ? { to: startOfDate(to, 1) } : {}),
    ...(q ? { q } : {}),
    ...(search.tagId ? { tagId: search.tagId } : {}),
    ...(search.category ? { categoryId: [search.category] } : {}),
    ...(search.flow ? { flow: search.flow } : {}),
    descending: true,
    limit,
  }
}

// startOfDate is the instant a local date, moved by days, starts at.
function startOfDate(date: string, days: number): string {
  const [year, month, day] = date.split("-").map(Number)
  return new Date(year, month - 1, day + days).toISOString()
}

// isDate is whether value is a date such as "2026-12-31" that exists: the
// Date constructor would roll "2026-02-30" over into March.
function isDate(value: unknown): value is string {
  if (typeof value !== "string" || !/^\d{4}-\d{2}-\d{2}$/.test(value)) {
    return false
  }
  const [year, month, day] = value.split("-").map(Number)
  const date = new Date(year, month - 1, day)
  return date.getFullYear() === year && date.getMonth() === month - 1 && date.getDate() === day
}

function isId(value: unknown): value is number {
  return typeof value === "number" && Number.isInteger(value) && value > 0
}
