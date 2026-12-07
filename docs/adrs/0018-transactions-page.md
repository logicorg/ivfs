# ADR 0018: A transactions page: filtered, cursor-paged listing

- Status: Accepted
- Date: 2026-11-07, revised 2026-12-06
- Related: [ADR 0007](0007-web-ui-and-http-gateway.md) (one workflow per endpoint,
  filters in typed search params), [ADR 0008](0008-intent-level-transactions.md)
  (income, expense, transfer are intents, not stored kinds),
  [ADR 0015](0015-net-worth-over-time.md) (payload limits),
  [ADR 0019](0019-currency-neutral-categories.md) (the category filter),
  [ADR 0021](0021-tagging-journal-entries.md) (tags on entries), and
  [ADR 0022](0022-debts-and-real-assets.md) (split expenses, transfers with
  charges). Issue: logicorg/ivfs#7
- Amended by: [ADR 0024](0024-joint-accounts.md) (the flow of an entry on a
  co-owner's share balance)

## Context

Users can record income, expense, and transfer, but have no page to browse
them. The wanted page lists transactions and filters them by date range (with
a default), name, tag, category, and flow (expense, transfer, income).

What exists:

- `GET /api/journal-entries` runs `ListJournalEntries`, which filters by one
  ledger account, categories (and the categories under them), counterparty,
  external id, status, and a half-open date range, and pages with a keyset
  cursor on `(occurred_at, id)`. A page is 100 entries by default and 500 at
  most, and the response carries each entry's postings and tags.
- Entries have tags (ADR 0021), in `ledger.journal_entry_tag`, indexed on
  `tag_id`. Nothing filters on them yet.
- There is no text search and no flow filter.
- The flow is not stored. ADR 0008 derives it from the accounts an entry
  posts to, and since ADR 0022 an entry may have more than two postings: an
  expense split over several categories, a transfer with charges. The gateway
  already reads an entry back as an expense, income, or transfer to fill the
  correction forms (`transactionOf`).
- The issue's concern: results approaching Temporal's 2 MB payload limit might
  need an external store such as Redis.

## Decision

### The payload limit is met by paging, not by storage

A page is capped at 500 entries (`MaxJournalEntriesLimit`). With two to four
postings each, a page is on the order of 200 KB, well under the 512 KB warning
and 2 MB limit (ADR 0015). The page never grows with the number of
transactions, so no external store is introduced: Redis would add a second
system, a lifetime for cached results, and a path around the workflow
boundary, to solve a size that cannot occur. The UI loads further pages on
scroll with the cursor (infinite scroll through the generated TanStack Query
hooks); no offset pagination and no total count are offered, since both
degrade or cost a full scan on large ledgers.

### Extend the existing list, do not add a second one

`ListJournalEntriesParams` gains optional filters that are ANDed with the
existing ones, evaluated in SQL inside the same activity so cursor paging
stays correct:

| Filter | Meaning |
| --- | --- |
| `Query` | case-insensitive substring of the description or the counterparty's name; `%`, `_`, and `\` match themselves |
| `TagIDs` | entries with any of these tags |
| `Flow` | `expense`, `income`, or `transfer`, as defined below |
| `CategoryIDs` | exists: entries with a posting in any of these categories or one under them |

Search does not match account or category names: those are filters of their
own, and matching them would make a search for "cash" return most of the
ledger.

The endpoint stays `GET /api/journal-entries`, with the new filters as query
parameters `q`, `tagId`, and `flow`. A new `/api/transactions` list is not
added: it would duplicate the cursor, the posting loading, and the tests for
the same rows.

### The flow of an entry

A balance is a posting to an asset or liability account of a financial
account. Counting an entry's postings by kind:

| Flow | Balances | Expense postings | Income postings |
| --- | --- | --- | --- |
| `expense` | 1 | at least 1 | none |
| `income` | 1 | none | at least 1 |
| `transfer` | 2 | any (charges) | none |

FX clearing postings are ignored, so a transfer between currencies is a
transfer. An entry with a posting to a brokerage's "Investments" account (a
trade, a vest) has no flow, nor has anything else the table does not match,
such as an opening balance. With a flow filter set, entries without a flow are
left out; without one, they are listed.

Sides are not looked at. A refund, which credits "Expenses", is an expense, so
it is listed next to the purchase it reverses rather than under no flow at
all. This is looser than `transactionOf`, which only reads back what the
correction forms can show.

The rule is written twice: as SQL, for the filter, and as Go, for a `flow`
field on each entry the API returns, which the page shows as the row's type.
A test runs the same entries through both and requires them to agree, so a
row never shows a type its filter leaves out.

### The page

The page is at `/transactions`, and every filter lives in the route's typed
search params (ADR 0007) so a filtered view is linkable. The date range
defaults to the current month in the UI, not in the API, whose zero value
keeps meaning "no bound". Entries are listed newest first, and a row opens the
existing journal entry sheet.

`Entry` in the API gains the counterparty's id and name, which only the detail
returns today, and the flow.

## Options considered

1. **Extend `ListJournalEntries` with SQL filters (chosen).** Reuses cursor,
   postings, and the gateway; filters stay consistent with the page boundary.
2. **A new transactions read model**: a table or view with flow, category,
   and description denormalised per entry. Fast to filter and index, but a
   second source of truth to keep in step with deletes, replacements
   (ADR 0017), and reversals (ADR 0011). Revisit if the `EXISTS` filters prove
   slow.
3. **Fetch everything and filter in the browser.** Fine for hundreds of rows,
   fails at the volumes the issue worries about.
4. **Result in external storage (Redis)**, with only a key in the workflow
   result. Rejected above: paging removes the need.
5. **Offset pagination.** Simple page numbers, but unstable under concurrent
   inserts and slow at depth; keyset is already implemented.
6. **Store the flow on the entry** when it is recorded. Cheap to filter, but
   old entries need a backfill, every update workflow must keep it right, and
   ADR 0008 deliberately keeps intents out of the ledger.
7. **Derive the row's type in the UI** from the postings. No API change, but a
   third copy of the rule, in TypeScript, that no test holds to the SQL.

## Consequences

- `ListJournalEntriesParams` and its activity grow; the existing callers (an
  account's or a counterparty's statement) are unaffected because a zero
  filter is not applied. The MCP tool takes the params as they are and gains
  the filters with them.
- Substring search uses `ILIKE`, which scans. A `pg_trgm` index on
  `journal_entry.description` is the cheap next step if it matters.
- Flow filtering aggregates an entry's postings and their accounts per
  candidate row.
- The list loads each entry's counterparty.
