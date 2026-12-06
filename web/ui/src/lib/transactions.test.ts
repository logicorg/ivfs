import { describe, expect, it } from "vitest"

import { shownDates, transactionsQuery, transactionsSearch, type TransactionsSearch } from "./transactions"

describe("transactionsSearch", () => {
  const cases: { name: string; search: Record<string, unknown>; want: TransactionsSearch }[] = [
    { name: "nothing", search: {}, want: {} },
    {
      name: "every filter",
      search: { from: "2026-01-01", to: "2026-01-31", q: "tesco", tagId: [3, 4], category: 40, flow: "expense", entry: 7 },
      want: { from: "2026-01-01", to: "2026-01-31", q: "tesco", tagId: [3, 4], category: 40, flow: "expense", entry: 7 },
    },
    { name: "a search the router read as a number", search: { q: 2026 }, want: { q: "2026" } },
    { name: "a blank search", search: { q: "  " }, want: {} },
    { name: "a single tag", search: { tagId: 3 }, want: { tagId: [3] } },
    { name: "a repeated tag", search: { tagId: [3, 3] }, want: { tagId: [3] } },
    { name: "tags that are not ids", search: { tagId: [0, -1, 1.5, "3"] }, want: {} },
    { name: "a date that does not exist", search: { from: "2026-02-30" }, want: {} },
    { name: "a date that is not one", search: { to: "yesterday" }, want: {} },
    { name: "an unknown flow", search: { flow: "refund" }, want: {} },
    { name: "a category and an entry that are not ids", search: { category: 0, entry: "7" }, want: {} },
  ]

  for (const { name, search, want } of cases) {
    it(name, () => {
      expect(transactionsSearch(search)).toEqual(want)
    })
  }

  it("sets every key, so the router's raw value of a dropped one does not survive", () => {
    const keys = ["from", "to", "q", "tagId", "category", "flow", "entry"]
    expect(Object.keys(transactionsSearch({})).sort()).toEqual(keys.sort())
  })
})

describe("shownDates", () => {
  const now = new Date(2026, 1, 14, 12)
  const cases: { name: string; search: TransactionsSearch; want: { from?: string; to?: string } }[] = [
    { name: "the current month by default", search: {}, want: { from: "2026-02-01", to: "2026-02-28" } },
    { name: "a range", search: { from: "2025-12-01", to: "2026-01-15" }, want: { from: "2025-12-01", to: "2026-01-15" } },
    { name: "a range open at the end", search: { from: "2025-12-01" }, want: { from: "2025-12-01" } },
    { name: "a range open at the start", search: { to: "2025-12-31" }, want: { to: "2025-12-31" } },
  ]

  for (const { name, search, want } of cases) {
    it(name, () => {
      expect(shownDates(search, now)).toEqual(want)
    })
  }
})

describe("transactionsQuery", () => {
  const now = new Date(2026, 1, 14, 12)
  // Built from local fields, so each case means the same in any time zone.
  const start = (year: number, month: number, day: number) => new Date(year, month - 1, day).toISOString()
  const cases: { name: string; search: TransactionsSearch; want: ReturnType<typeof transactionsQuery> }[] = [
    {
      name: "the current month, newest first",
      search: {},
      want: { from: start(2026, 2, 1), to: start(2026, 3, 1), descending: true, limit: 50 },
    },
    {
      name: "every filter, with the last date included",
      search: { from: "2026-01-01", to: "2026-01-31", q: " tesco ", tagId: [3, 4], category: 40, flow: "expense", entry: 7 },
      want: {
        from: start(2026, 1, 1),
        to: start(2026, 2, 1),
        q: "tesco",
        tagId: [3, 4],
        categoryId: [40],
        flow: "expense",
        descending: true,
        limit: 50,
      },
    },
    {
      name: "a range open at the end",
      search: { from: "2025-12-31" },
      want: { from: start(2025, 12, 31), descending: true, limit: 50 },
    },
  ]

  for (const { name, search, want } of cases) {
    it(name, () => {
      expect(transactionsQuery(search, now, 50)).toEqual(want)
    })
  }
})
