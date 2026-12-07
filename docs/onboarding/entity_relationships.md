# How the entities relate

This page maps every persisted entity and the references between them, as they
are in `pkg/model` and the constraints installed by `pkg/sqllib`. It is the
structural companion to [the ledger model, in practice](ledger_examples.md),
which walks through what the entities mean with worked examples.

## At a glance

One person's setup, as the model sees it:

```text
Institution: Revolut
├── FinancialAccount: Revolut Personal
│   ├── LedgerAccount: Cash                (asset, EUR)
│   ├── LedgerAccount: Savings vault       (asset, EUR)
│   └── LedgerAccount: Cash                (asset, USD)
├── FinancialAccount: Revolut Joint      (co-owned by Anna, at 0.5)
│   ├── LedgerAccount: Cash                (asset, EUR)
│   └── LedgerAccount: Share: Anna         (liability, EUR)
└── FinancialAccount: Revolut Business
    └── LedgerAccount: Cash                (asset, GBP)

Institution: Amex
└── FinancialAccount: Amex Gold
    └── LedgerAccount: Card balance        (liability, EUR)

Institution: Interactive Brokers
└── FinancialAccount: IBKR
    ├── LedgerAccount: Cash                (asset, EUR)
    ├── LedgerAccount: Investments         (asset, EUR)
    ├── LedgerAccount: Cash                (asset, USD)
    ├── LedgerAccount: Investments         (asset, USD)
    └── units of AAPL, VWCE, ...           (position movements, not ledger accounts)

Institution: Physical cash
└── FinancialAccount: Wallet
    └── LedgerAccount: Cash                (asset, EUR)

No institution, no financial account:
├── LedgerAccount: Expenses                (expense, EUR)
├── LedgerAccount: Expenses                (expense, USD)
├── LedgerAccount: Income                  (income, EUR)
├── LedgerAccount: Opening balances        (equity, EUR)
├── LedgerAccount: Opening balances        (equity, USD)
├── LedgerAccount: FX clearing             (asset, EUR)
└── LedgerAccount: FX clearing             (asset, USD)
```

- An **institution** is who you deal with; a **financial account** is one
  relationship with it (personal, joint, business, a card, a brokerage
  account); a **ledger account** is one balance in one currency.
- A financial account may hold several currencies, and several balances in the
  same currency when the money is kept apart, like a savings vault.
- A ledger account's name only has to make sense within its financial account
  and currency: "Cash" appears several times above, and each is a different
  balance. An account with no financial account is unique by its name, kind,
  and currency, so each currency has its own "Opening balances", "FX
  clearing", "Expenses", and "Income".
- Shares are not a balance: units of an asset are held by the financial account
  itself, through position movements.
- A joint account has co-owners, each a counterparty with a fixed share, and a
  "Share" balance for each of them in each currency: what the account owes
  that co-owner. The person's part is the rest
  ([ADR 0024](../adrs/0024-joint-accounts.md)).
- Equity and clearing accounts, "Expenses", and "Income" belong to no
  institution.
- A category is not a ledger account. It has a kind and no currency, and nests
  under another category of the same kind, at most three levels deep
  (Food > Groceries > Supermarket). An expense in any currency debits
  "Expenses" of that currency, with the category on the posting.
- This is the structure the account setup facade creates
  ([ADR 0006](../adrs/0006-intent-level-account-setup.md)): `OpenAccount` gives
  a bank or cash account "Cash", a card "Card balance", and a brokerage "Cash"
  and "Investments" in each of its currencies, with the shared "Opening
  balances" and "FX clearing" of each currency. `AddBalance` adds the others,
  such as a savings vault. A wallet belongs to the institution "Physical
  cash", which is created on first use.

## The diagrams

The model is split into four diagrams, one per concern, so that no single
picture has every line crossing every other. An entity that appears in more
than one diagram has its fields listed only in the first. Only identifiers,
references, and fields that take part in a rule are shown: `PK` is the primary
key, `FK` a foreign key, and `UK` a field that is unique on its own.

## Accounts: where the money is

```mermaid
erDiagram
    Institution ||--o{ FinancialAccount : "holds"
    FinancialAccount |o--o{ LedgerAccount : "groups"
    Currency ||--o{ LedgerAccount : "denominates"
    FinancialAccount ||--o{ FinancialAccountCoOwner : "is co-owned by"
    Counterparty ||--o{ FinancialAccountCoOwner : "co-owns"
    Counterparty |o--o{ LedgerAccount : "is owed a share balance"

    Institution {
        int64 id PK
        string name UK
        string kind
    }
    FinancialAccount {
        int64 id PK
        int64 institution_id FK
        string name
        string external_id "optional"
    }
    LedgerAccount {
        int64 id PK
        int64 financial_account_id FK "optional"
        int64 currency_id FK
        int64 counterparty_id FK "optional, a share balance's co-owner"
        string name
        string kind "asset, liability, equity, income, expense"
    }
    FinancialAccountCoOwner {
        int64 financial_account_id PK, FK
        int64 counterparty_id PK, FK
        decimal share "above 0; below 1 with the others'"
    }
    Currency {
        int64 id PK
        string code UK
        string name UK
        int precision
    }
```

Only a `LedgerAccount` has a balance, and it is always in exactly one currency.
A `FinancialAccount` is a relationship with an `Institution`, such as "my
Revolut account", and has no currency and no balance of its own. It groups the
ledger accounts that belong to it, which is how one Revolut account holds a EUR
balance and a USD balance at the same time: two ledger accounts under one
financial account.

`financial_account_id` is optional. Equity accounts, clearing accounts, and
the "Expenses" and "Income" of each currency belong to no institution, so
they have none. Those two are the only expense and income accounts: what the
money was for is the category of a posting, below.

A joint account's co-owners are `FinancialAccountCoOwner` rows, fixed once the
account is open: a trigger refuses updates, and they are deleted only with
their account. A co-owner's share balance is a liability of the account whose
`counterparty_id` names them. The reference is `RESTRICT`, so a counterparty
that co-owns an account cannot be deleted. The `Counterparty` fields are in
the next diagram.

## Money movements

```mermaid
erDiagram
    JournalEntry ||--|{ Posting : "has"
    LedgerAccount ||--o{ Posting : "is posted to by"
    Category |o--o{ Posting : "classifies"
    Category |o--o{ Category : "parent of"
    Counterparty |o--o{ JournalEntry : "is named by"

    JournalEntry {
        int64 id PK
        int64 counterparty_id FK "optional"
        string idempotency_key UK "optional"
        string external_id "optional"
        string status "draft, posted"
    }
    Posting {
        int64 id PK
        int64 journal_entry_id FK
        int line_number
        int64 ledger_account_id FK
        int64 category_id FK "optional"
        decimal amount "always positive"
        string side "debit, credit"
    }
    Category {
        int64 id PK
        int64 parent_id FK "optional"
        string kind "income, expense"
        string name
    }
    Counterparty {
        int64 id PK
        string name UK
        string external_id "optional"
    }
```

A `JournalEntry` is one financial event. Once posted it has at least two
`Posting` rows, each a debit or a credit on one ledger account, and they
balance per currency. A counterparty is optional descriptive metadata on the
entry, not an account, and deleting one leaves its entries in place without it.

A `Category` says what an income or an expense was for. Only a posting to an
income or expense account may carry one, of the account's kind, and it must be
a category with no children. It has no currency, so "Groceries" is one row
however many currencies it is spent in, and no balance: its total is the sum
of its postings. Categories nest at most two parent links deep, and a child
has its parent's kind. Deleting one clears it from its postings, or sets a
replacement, and moves no money
([ADR 0019](../adrs/0019-currency-neutral-categories.md)).
A correction deletes the entry and records it again
([ADR 0011](../adrs/0011-deleting-journal-entries.md)). Reversing entries were
removed, and editing in place is decided but not built yet
([ADR 0017](../adrs/0017-editing-journal-entries.md)).

## Units of an asset

```mermaid
erDiagram
    FinancialAccount ||--o{ PositionMovement : "holds units through"
    Asset ||--o{ PositionMovement : "is moved by"
    JournalEntry |o--o{ PositionMovement : "pays for"
    Currency |o--o{ PositionMovement : "denominates cost basis"

    PositionMovement {
        int64 id PK
        int64 journal_entry_id FK "trade and vest only"
        int64 financial_account_id FK
        int64 asset_id FK
        int64 cost_basis_currency_id FK "optional"
        string idempotency_key "without an entry only"
        int line_number "without an entry only"
        string kind "trade, vest, split, transfer, adjustment"
    }
    Asset {
        int64 id PK
        string name
        string isin UK "optional"
        string ticker "optional"
    }
```

A `PositionMovement` records a change in how many units of an `Asset` a
`FinancialAccount` holds. Units belong to the financial account rather than to
a ledger account, because a holding of shares is not a currency balance. A
trade or a vest has a journal entry for its cash side; a split, a transfer, or
an adjustment has none, and carries its own idempotency key and line number
instead.

## Valuation reference data

```mermaid
erDiagram
    Asset ||--o{ AssetValue : "is priced by"
    Currency ||--o{ AssetValue : "denominates"
    Currency ||--o{ Conversion : "is converted from"
    Currency ||--o{ Conversion : "is converted to"

    AssetValue {
        int64 id PK
        int64 asset_id FK
        int64 currency_id FK
        decimal value
    }
    Conversion {
        int64 id PK
        int64 from_currency_id FK
        int64 to_currency_id FK
        decimal rate
    }
```

`AssetValue` (a market price of an asset) and `Conversion` (an observed exchange
rate) are reference data for valuation. No posting or movement refers to them.

`Tag` is left out of every diagram: it is flat reference data with a unique
`name`. `JournalEntryTag` links a tag to a journal entry, and is deleted with
either of them (ADR 0021).

## Uniqueness today

These are all the uniqueness rules the database enforces:

| Entity | Unique |
|---|---|
| `Institution` | `name` |
| `Currency` | `code`, and `name` |
| `Counterparty` | `name` |
| `Asset` | `isin`, when present |
| `Tag` | `name` |
| `JournalEntry` | `idempotency_key`, when present |
| `Posting` | `(journal_entry_id, line_number)` |
| `PositionMovement` | `(idempotency_key, line_number)` |
| `JournalEntryTag` | `(journal_entry_id, tag_id)` |

`FinancialAccount`, `LedgerAccount`, `AssetValue`, and `Conversion` have no
uniqueness rule beyond their ID.
