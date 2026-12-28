# RFC 0006: Statement ingestion — from an uploaded CSV to an accepted plan of transactions

- Status: Under discussion
- Date: 2026-12-26 (rev. 1: review-round fixes; rev. 2: merged useful parts of the LLM-proposes-ops draft, see "Alternatives considered")
- Related: [RFC 0001](0001-financial-account-identifiers.md), [ADR 0005](../adrs/0005-uniqueness-and-idempotent-creation.md), [ADR 0008](../adrs/0008-intent-level-transactions.md), [ADR 0013](../adrs/0013-users-and-per-user-databases.md), [ADR 0007](../adrs/0007-web-ui-and-http-gateway.md)

## Problem

Money enters the ledger only one transaction at a time (UI form, MCP). Goal:
upload a statement file, get a **plan** of transactions to record, revise it
zero or more times with structured edits, accept it. Applying posts the
transactions; the workflow ends.

## Scope

In:

- CSV bank statements only, via per-bank column profiles. Other formats,
  PDF/OCR, phone notifications: later parsers behind the same pipeline.
- Bank statements only, no broker statements: plans contain expenses, incomes,
  transfers applied through the ADR 0008 facades.
- Structured revisions only (change category/account/date/amount, drop an
  item, merge two into a transfer, split a transfer). No free-text, no LLM.
- Human-in-the-loop via Temporal Update + Query on one long-running workflow
  (today the codebase only starts workflows and waits ≤ 30 s,
  `web/api/gateway/workflow.go`).
- External S3-compatible storage (env-configured, no compose change), presigned
  PUT upload straight from the client.
- Multi-account files: per-row account column and sectioned exports with a
  repeated header row per account block.
- Best-effort transfer recognition plus a "mark as transfer" plan edit.
- Plan versioning, reminder timers, learning loop (below).

Out: non-CSV formats, notifications, broker statements/trades, free-text
revisions, balance reconciliation assertions, aggregator APIs, compose changes.

## How it works

```text
client --presigned PUT--> S3 (gateway-minted key users/<uid>/<uuid>.csv)
client --POST /api/ingestion/imports--> gateway --> IngestionWorkflow,
  workflow ID = import ID (workflowrun.Joining, USE_EXISTING)
Parse -> Normalize -> PersistRaw -> MapAccounts -> Dedup -> Classify
  -> DetectTransfers -> build plan state -> wait on Updates
  -> Accept(planVersion) -> apply per item -> complete
```

All stages are activities; workflow code stays deterministic per
`finance/workflows/idempotency.go` (`workflow.SideEffect` for anything not
from an activity result).

1. **Parse** (streaming, hard caps): S3 read via `io.LimitReader` with byte
   cap, row cap, per-row byte cap — fail cleanly, never OOM. BOM/charset
   detection (UTF-16 exports exist). A profile matches when all its required
   columns are present; extras ignored and reported; most specific wins,
   confidence recorded. No match → fuzzy column-name cosine → generic
   positional profile → structured error naming the header. Profiles versioned
   (`profile@v1`, `@v2`). A header-looking row mid-file is a section
   boundary carrying account context.
2. **Normalize**: locale (decimal/thousands separators, ordered date formats)
   from the profile, never guessed per row; unmatched date format or
   ambiguous amount → row rejected. Sign vs debit/credit columns: precedence
   per profile. Status column mapped per profile; pending rows become items
   flagged `pending` (reviewable, excluded from totals and apply). Balance
   rows filtered per profile. Currency: row, else statement, else account.
   Statement timezone pinned by profile; `occurredAt` stored UTC. `rowKey` =
   SHA-256 over canonical raw row, computed once, stored, never recomputed —
   user edits must not change it.
3. **PersistRaw** (mutating, idempotent on import ID + row number, own
   idempotency test): rows land in `ingestion.raw_transaction`.
4. **MapAccounts**: row/section account identifier →
   `FinancialAccount.ExternalID`, exact after normalization (IBAN spaces
   stripped, RFC 0001). No match → plan proposes a guess (last import of the
   institution, else its only account, else none); user confirms or changes.
5. **Dedup**, first hit wins:
   - Tier 1: `JournalEntry.external_id` = bank transaction ID, **scoped by
     source** (never globally). Needs a partial unique index on
     `(source, external_id)` — required migration.
   - Tier 2: entry already posted with the ingest key. Facades store
     `<kind>:<key>`, so stored key is `<kind>:ingest:<importID>:<rowKey>`;
     tier 2 resolves via `raw_transaction.journal_entry_id`. Re-upload =
     no-op.
   - Tier 3 fuzzy — **never hard-excludes**: same signed amount + date window
     + TF-IDF cosine above threshold → flagged possible-duplicate, excluded
     from apply until "keep as new". Repeated identical purchases are the
     norm; hard exclusion only via tiers 1–2.
6. **Classify** (suggestion only, confidence shown). Order: learned per-user
   rules (`ingestion.match_rule`, from past corrections) → per-profile merchant
   rules → per-profile regex extracting merchant vs terminal noise (digits as
   secondary exact feature, not TF-IDF tokens) → TF-IDF vs historical
   categorized postings, recency-weighted. Counterparty: normalized name, then
   fuzzy, against existing counterparties (retrieve-or-create rule).
7. **DetectTransfers**: pair debit on one balance with credit on another only
   on strong signal (exact amount AND high description similarity, or
   per-institution transfer keywords). Multiple candidate pairs → propose
   none; otherwise two items with a "pair with…" hint. User merge edit is
   validated in `Revise`: distinct balances; same currency, or `toAmount`
   given. Merged item carries the debit's `rowKey`.

### Plan and human loop

Plan served paginated from `ingestion.raw_transaction`, filtered by account
and status — never shipped whole from workflow state (5000-row statements).
Workflow state: per-item status + edit log + `plan_version`. Item:

```text
{ kind: expense | income | transfer, confidence, rationale, accountId,
  amount, occurredAt, description, categoryId?, counterparty?,
  from/to (transfer), pending?,
  status: proposed-new | possible-duplicate | already-recorded | dropped }
```

- **Query** `GetPlanState`: gateway hydrates the plan from the session user's
  own DB, resolving import ID there first (import IDs are UUIDs; Temporal
  query/update bypasses the worker interceptor, so this gateway check is the
  authorization boundary).
- **Update** `Revise(edits)`: pure, replay-safe; records edits, mutates state,
  sets dirty flag → main loop runs `ReclassifyActivity` between waits. Never
  runs TF-IDF or DB lookups in the handler.
- **Update** `Accept(planVersion)`: rejected with `ErrInvalidParameter` if
  `planVersion` is not current — user applies exactly what they saw. Validates
  every item: account, amount, date, category (expense/income), row currency =
  account currency. Gateway helpers map update rejections to 422
  (`gateway.WorkflowError` only maps workflow errors).

Timers while waiting: reminder at 24 h, escalation at 7 d (`NotifyActivity`,
never mutates plan), execution timeout as terminal expiry (proposal 30 d,
named, not the 30 s `WorkflowExecutionTimeout` of `gateway.RunWorkflow` — new
gateway helpers required, pattern from `web/api/gateway/deletion.go`).
Timeout → import `expired`; re-upload creates a new one. Workflow ID = import
ID (`Joining` + `USE_EXISTING`), so retried POST joins; import row
retrieve-or-insert on (user, bucket+key). User deleted mid-wait → activities
fail `ErrUnauthenticated`, import stays `planning` until expiry.
Overlapping `planning` import for same account + date range → refuse or link.

Learned corrections persisted by `LearnRulesActivity` into
`ingestion.match_rule`, consulted first in Classify — same fix not asked twice.

### Applying

`Accept` is per-item and re-runnable: child workflows `RecordExpense` /
`RecordIncome` / `RecordTransfer` (ADR 0008), idempotency key
`ingest:<importID>:<rowKey>` (stored `<kind>:ingest:…`), `external_id` set to
bank transaction ID when present. Retrieve-or-insert + unique `idempotency_key`
(ADR 0005) → retried/replayed apply posts nothing twice; re-accept after
mid-apply failure resumes. Per-item results on `raw_transaction`; `MarkApplied`
flips import to `applied` (retrieve-or-insert, own idempotency test). Stage
failures → workflow catches → idempotent `MarkFailed`.

## Storage and upload

External S3 from env (endpoint, bucket, keys); worker reads with server-side
credentials, never the presigned URL. Gateway mints the key
(`users/<uid>/<uuid>.csv`, never client-supplied), presigns PUT-only, short
TTL, `Content-Length` range bounding upload size. Default: delete raw object
after successful parse (configurable ≤ 7 d TTL); durable copy is
`raw_transaction` in the per-user DB. Longer retention → per-user KMS,
bucket lifecycle = operator's.

## Data model (per-user DB, ADR 0013)

```text
ingestion.import
  id (UUID = workflow ID), bucket+key, filename, detected_profile + confidence,
  status: parsing|planning|accepted|applied|failed|expired,
  plan_version, error, timestamps; unique (user, bucket, key)

ingestion.raw_transaction
  id, import_id FK, row_number, row_key, account identifier?, external_id?,
  occurred_at UTC, amount, currency, description, counterparty?, pending,
  plan status, confidence, rationale, journal_entry_id?

ingestion.match_rule
  id, kind + pattern (exact/regex over merchant/account/description),
  target: category_id | counterparty name | financial_account_id,
  source: user-correction, created_at
```

Migration: partial unique index on `journal_entry (source, external_id)` where
`external_id` not null.

## Component layout

`ingestion/` next to `finance/`, registered like `finance/registration`:
`ingestion/workflows` (one op per file),
`ingestion/activities/{parse,normalize,match,persist}`,
`ingestion/profiles` (versioned CSV profiles), `ingestion/matching` (TF-IDF).
Gateway: `web/api/ingestion` — presign, create import, get plan, revise,
accept. S3 behind a small interface (env-configured; fake in tests).

## Matching

- TF-IDF + cosine over descriptions after per-profile merchant extraction. Pure
  Go, deterministic, in an activity, thresholds as constants tuned on fixtures.
  No embeddings: no external service, testable, sufficient at statement scale.
- Exact numeric match on amount + date window for dedup and transfers — money
  exact, text fuzzy.
- Counterparty/category: name-based retrieve-or-create; TF-IDF only suggests.

## Testing

- Parser: fixture CSVs per profile — malformed rows, sectioned multi-account
  files, pending rows, header drift.
- Matching: threshold tiers, incl. repeated-purchase (same merchant+amount
  must not hard-dedup).
- Activities: one `temporaltesting.TemporalDBUnitTestSuite` on real PG; every
  mutating activity (persist, mark status) has an idempotency test.
- Workflow: mocked activities (`env.OnActivity`); handler tests — revise,
  invalid revise rejected, merge validation, accept, accept with missing
  fields, accept with stale version, re-accept after partial failure.
- End to end: apply twice, re-import same file → no new entries.

## Open questions

- Depends on [RFC 0001](0001-financial-account-identifiers.md): v1 matches on
  `FinancialAccount.ExternalID` (its Option B); Option A (identifier rows)
  changes only `MapAccounts`.
- Cross-currency transfer pairing: exact amount, or FX tolerance?
- Execution timeout value (proposal 30 d); reminder cadence (proposal 24 h/7 d).
