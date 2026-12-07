import type { Entry } from "@/api"

import { addDecimals, compareDecimals } from "./decimal"

// An EntryAmount is how much an entry moves in one currency. yours is the
// person's part of it, set only when an entry on a joint account leaves them
// a different part: a co-owner's part of a shared amount, or all of what a
// co-owner moves alone, is not theirs.
export type EntryAmount = { currencyId: number; amount: string; yours?: string }

// entryAmounts is how much an entry moves in each currency: the sum of its
// debits in it, which a balanced entry matches with its credits. An entry
// between currencies, such as an exchange, has one amount for each, in the
// order its postings first use them.
export function entryAmounts(entry: Entry): EntryAmount[] {
  const totals = new Map<number, { amount: string; yours: string; shared: boolean }>()
  for (const posting of entry.postings) {
    const total = totals.get(posting.currencyId) ?? { amount: "0", yours: "0", shared: false }
    if (posting.side === "debit") {
      total.amount = addDecimals(total.amount, posting.amount)
    }
    // The person's part posts to "Expenses" or "Income", or to "Opening
    // balances" for an opening balance, and a co-owner's to their share
    // balance, which the postings mark.
    if (posting.kind === "expense" || posting.kind === "income" || posting.kind === "equity") {
      total.yours = addDecimals(total.yours, posting.amount)
    }
    total.shared ||= posting.coOwnerId !== undefined
    totals.set(posting.currencyId, total)
  }
  return [...totals.entries()].map(([currencyId, { amount, yours, shared }]) =>
    shared && compareDecimals(yours, amount) !== 0 ? { currencyId, amount, yours } : { currencyId, amount },
  )
}
