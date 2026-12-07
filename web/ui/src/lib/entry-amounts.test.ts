import { describe, expect, it } from "vitest"

import type { Entry, Posting } from "@/api"

import { entryAmounts, type EntryAmount } from "./entry-amounts"

const posting = (lineNumber: number, side: Posting["side"], amount: string, currencyId = 1, extra: Partial<Posting> = {}): Posting => ({
  lineNumber,
  ledgerAccountId: lineNumber,
  ledgerAccountName: `Account ${lineNumber}`,
  kind: "asset",
  currencyId,
  amount,
  side,
  ...extra,
})
const expense = { kind: "expense", categoryId: 40 } as const
const income = { kind: "income", categoryId: 41 } as const
const annasShare = { kind: "liability", coOwnerId: 4 } as const

const entry = (...postings: Posting[]): Entry => ({ id: 1, occurredAt: "2026-01-31T10:00:00Z", status: "posted", postings, tags: [] })

describe("entryAmounts", () => {
  const cases: { name: string; entry: Entry; want: EntryAmount[] }[] = [
    { name: "an expense", entry: entry(posting(1, "debit", "12.5"), posting(2, "credit", "12.5")), want: [{ currencyId: 1, amount: "12.5" }] },
    {
      name: "a split across categories",
      entry: entry(posting(1, "debit", "10"), posting(2, "debit", "2.25"), posting(3, "credit", "12.25")),
      want: [{ currencyId: 1, amount: "12.25" }],
    },
    {
      name: "an exchange, one amount for each currency in the order they appear",
      entry: entry(posting(1, "credit", "100", 2), posting(2, "debit", "100", 2), posting(3, "debit", "92", 1), posting(4, "credit", "92", 1)),
      want: [
        { currencyId: 2, amount: "100" },
        { currencyId: 1, amount: "92" },
      ],
    },
    {
      name: "a shared expense on a joint account, the person's part apart",
      entry: entry(
        posting(1, "debit", "5.01", 1, expense),
        posting(2, "debit", "4.99", 1, { ...annasShare, categoryId: 40 }),
        posting(3, "credit", "10"),
      ),
      want: [{ currencyId: 1, amount: "10", yours: "5.01" }],
    },
    {
      name: "a shared income on a joint account",
      entry: entry(posting(1, "debit", "100"), posting(2, "credit", "70", 1, income), posting(3, "credit", "30", 1, { ...annasShare, categoryId: 41 })),
      want: [{ currencyId: 1, amount: "100", yours: "70" }],
    },
    {
      name: "a co-owner's deposit, none of it the person's",
      entry: entry(posting(1, "debit", "500"), posting(2, "credit", "500", 1, annasShare)),
      want: [{ currencyId: 1, amount: "500", yours: "0" }],
    },
    {
      name: "a gift from a co-owner's share, all of it the person's",
      entry: entry(posting(1, "debit", "40", 1, expense), posting(2, "credit", "40", 1, annasShare)),
      want: [{ currencyId: 1, amount: "40" }],
    },
    {
      name: "an opening balance of a joint account, the person's part on its equity account",
      entry: entry(posting(1, "debit", "1000"), posting(2, "credit", "500", 1, annasShare), posting(3, "credit", "500", 1, { kind: "equity" })),
      want: [{ currencyId: 1, amount: "1000", yours: "500" }],
    },
    {
      name: "an expense on an account that is not joint, with no part apart",
      entry: entry(posting(1, "debit", "12", 1, expense), posting(2, "credit", "12")),
      want: [{ currencyId: 1, amount: "12" }],
    },
  ]

  for (const { name, entry, want } of cases) {
    it(name, () => {
      expect(entryAmounts(entry)).toEqual(want)
    })
  }
})
