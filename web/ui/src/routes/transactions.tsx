import { useEffect, useRef, useState } from "react"
import { useInfiniteQuery, useQuery } from "@tanstack/react-query"
import { createFileRoute } from "@tanstack/react-router"

import { listCategoriesOptions, listCurrenciesOptions, listJournalEntriesInfiniteOptions } from "@/api/@tanstack/react-query.gen"
import { ProblemMessages } from "@/components/form-fields"
import { JournalEntrySheet } from "@/components/journal-entry-sheet"
import { useFormatAmount } from "@/components/privacy-provider"
import { TagPicker } from "@/components/tag-picker"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { categoryRows } from "@/lib/category-tree"
import { formatDate } from "@/lib/dates"
import { entryAmounts } from "@/lib/entry-amounts"
import { postingName } from "@/lib/statement"
import { flows, shownDates, transactionsQuery, transactionsSearch, type Flow, type TransactionsSearch } from "@/lib/transactions"

// pageSize is how many entries each scroll to the bottom loads.
const pageSize = 50

// all is the choice of a select that filters nothing, as a select item
// cannot have an empty value.
const all = "all"

// searchDelay is how long typing pauses before the search runs, so each
// keystroke does not start a request.
const searchDelay = 300

export const Route = createFileRoute("/transactions")({
  validateSearch: transactionsSearch,
  component: TransactionsScreen,
})

// TransactionsScreen lists the entries the filters in the URL keep, newest
// first, and opens one in the entry sheet.
function TransactionsScreen() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  // Filtering replaces the history entry, so going back leaves the page
  // rather than undoing each keystroke.
  const filter = (next: Partial<TransactionsSearch>) =>
    navigate({ search: (previous) => ({ ...previous, ...next, entry: undefined }), replace: true })

  return (
    <div className="flex max-w-6xl flex-col gap-6">
      <h1 className="text-2xl font-semibold">Transactions</h1>
      <Filters search={search} filter={filter} onClear={() => void navigate({ search: {}, replace: true })} />
      <Entries
        search={search}
        onSelect={(entryId) => navigate({ search: (previous) => ({ ...previous, entry: entryId }), replace: search.entry !== undefined })}
      />
      <JournalEntrySheet
        entryId={search.entry}
        onSelect={(entryId) => navigate({ search: (previous) => ({ ...previous, entry: entryId }) })}
      />
    </div>
  )
}

type FiltersProps = {
  search: TransactionsSearch
  filter: (next: Partial<TransactionsSearch>) => void
  onClear: () => void
}

// Filters edits the filters of the URL.
function Filters({ search, filter, onClear }: FiltersProps) {
  const categories = useQuery(listCategoriesOptions({ query: { includeClosed: true } }))
  const dates = shownDates(search, new Date())
  const [text, setText] = useState(search.q ?? "")

  useEffect(() => {
    if (text === (search.q ?? "")) {
      return
    }
    const timer = setTimeout(() => filter({ q: text.trim() === "" ? undefined : text }), searchDelay)
    return () => clearTimeout(timer)
    // Only typing starts a search; filter changes identity on every render.
  }, [text])

  // Changing one end keeps the other where it is shown, so moving the start
  // of the default month does not open its end.
  const setDate = (end: "from" | "to", value: string) => filter({ ...dates, [end]: value === "" ? undefined : value })

  return (
    <div className="flex flex-wrap items-end gap-4">
      <div className="flex min-w-56 flex-1 flex-col gap-2">
        <Label htmlFor="transactions-q">Search</Label>
        <Input
          id="transactions-q"
          type="search"
          placeholder="Description or counterparty"
          value={text}
          onChange={(event) => setText(event.target.value)}
        />
      </div>
      <div className="flex flex-col gap-2">
        <Label htmlFor="transactions-from">From</Label>
        <Input id="transactions-from" type="date" value={dates.from ?? ""} onChange={(event) => setDate("from", event.target.value)} />
      </div>
      <div className="flex flex-col gap-2">
        <Label htmlFor="transactions-to">To</Label>
        <Input id="transactions-to" type="date" value={dates.to ?? ""} onChange={(event) => setDate("to", event.target.value)} />
      </div>
      <div className="flex flex-col gap-2">
        <Label htmlFor="transactions-flow">Type</Label>
        <Select value={search.flow ?? all} onValueChange={(value) => filter({ flow: value === all ? undefined : (value as Flow) })}>
          <SelectTrigger id="transactions-flow" className="w-32">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={all}>All</SelectItem>
            {flows.map(({ value, label }) => (
              <SelectItem key={value} value={value}>
                {label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <div className="flex flex-col gap-2">
        <Label htmlFor="transactions-category">Category</Label>
        <Select
          value={search.category ? String(search.category) : all}
          onValueChange={(value) => filter({ category: value === all ? undefined : Number(value) })}
          disabled={!categories.isSuccess}
        >
          <SelectTrigger id="transactions-category" className="w-48">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={all}>All</SelectItem>
            {categoryRows(categories.data?.categories ?? []).map(({ category, depth }) => (
              <SelectItem key={category.id} value={String(category.id)}>
                <span style={{ paddingLeft: `${depth}rem` }}>{category.name}</span>
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <div className="flex w-48 flex-col gap-2">
        <Label htmlFor="transactions-tags">Tags</Label>
        <TagPicker
          id="transactions-tags"
          value={search.tagId ?? []}
          onChange={(ids) => filter({ tagId: ids.length > 0 ? ids : undefined })}
        />
      </div>
      <Button
        variant="ghost"
        onClick={() => {
          setText("")
          onClear()
        }}
      >
        Clear
      </Button>
    </div>
  )
}

// Entries lists the entries search keeps, loading the next page as the end
// of the list scrolls into view. Narrow screens drop the type and the
// accounts, which the sheet shows, so the amount stays in view.
function Entries({ search, onSelect }: { search: TransactionsSearch; onSelect: (entryId: number) => void }) {
  const currencies = useQuery(listCurrenciesOptions())
  const byID = new Map(currencies.data?.currencies.map((currency) => [currency.id, currency]))
  const formatAmount = useFormatAmount()
  const entries = useInfiniteQuery({
    ...listJournalEntriesInfiniteOptions({ query: transactionsQuery(search, new Date(), pageSize) }),
    // The first page has no after; each next page is after the previous one.
    initialPageParam: {},
    getNextPageParam: (page) => page.next,
  })
  const end = useRef<HTMLDivElement>(null)
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = entries

  useEffect(() => {
    const target = end.current
    if (!target || !hasNextPage) {
      return
    }
    const observer = new IntersectionObserver((seen) => {
      if (seen.some((item) => item.isIntersecting) && !isFetchingNextPage) {
        void fetchNextPage()
      }
    })
    observer.observe(target)
    return () => observer.disconnect()
  }, [hasNextPage, isFetchingNextPage, fetchNextPage])

  if (entries.isPending) {
    return <p className="text-muted-foreground">Loading…</p>
  }
  if (entries.isError) {
    return <ProblemMessages error={entries.error} />
  }

  const list = entries.data.pages.flatMap((page) => page.entries)
  if (list.length === 0) {
    return <p className="text-muted-foreground">No transactions match these filters.</p>
  }

  return (
    <div className="flex flex-col gap-3">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead className="w-32">Date</TableHead>
            <TableHead>Description</TableHead>
            <TableHead className="hidden w-28 sm:table-cell">Type</TableHead>
            <TableHead className="hidden md:table-cell">Accounts</TableHead>
            <TableHead className="text-right">Amount</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {list.map((item) => (
            <TableRow key={item.id} className="cursor-pointer" onClick={() => onSelect(item.id)}>
              <TableCell className="text-muted-foreground">{formatDate(item.occurredAt)}</TableCell>
              <TableCell>
                <button
                  type="button"
                  className="flex flex-col items-start text-left hover:underline"
                  onClick={(event) => {
                    event.stopPropagation()
                    onSelect(item.id)
                  }}
                >
                  {item.description ?? <span className="text-muted-foreground">Journal entry {item.id}</span>}
                  {item.counterpartyName && <span className="text-sm text-muted-foreground">{item.counterpartyName}</span>}
                </button>
                {item.tags.length > 0 && (
                  <div className="mt-1 flex flex-wrap gap-1">
                    {item.tags.map((tag) => (
                      <Badge key={tag.id} variant="outline">
                        {tag.name}
                      </Badge>
                    ))}
                  </div>
                )}
              </TableCell>
              <TableCell className="hidden sm:table-cell">
                <div className="flex flex-wrap gap-1">
                  {item.flow && <Badge variant="secondary">{flows.find(({ value }) => value === item.flow)?.label}</Badge>}
                  {item.status === "draft" && <Badge variant="outline">Draft</Badge>}
                </div>
              </TableCell>
              <TableCell className="hidden text-muted-foreground md:table-cell">
                {[...new Set(item.postings.map(postingName))].join(", ")}
              </TableCell>
              <TableCell className="text-right tabular-nums">
                {entryAmounts(item).map(({ currencyId, amount, yours }) => {
                  const currency = byID.get(currencyId)
                  return (
                    <div key={currencyId}>
                      {formatAmount(amount, currency?.code ?? "", currency?.precision)}
                      {yours !== undefined && (
                        <div className="text-sm text-muted-foreground">
                          yours {formatAmount(yours, currency?.code ?? "", currency?.precision)}
                        </div>
                      )}
                    </div>
                  )
                })}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <div ref={end} />
      {hasNextPage && (
        <Button variant="outline" className="self-center" disabled={isFetchingNextPage} onClick={() => void fetchNextPage()}>
          {isFetchingNextPage ? "Loading…" : "Show older transactions"}
        </Button>
      )}
    </div>
  )
}
