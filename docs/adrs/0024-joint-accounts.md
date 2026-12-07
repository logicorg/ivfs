# ADR 0024: Joint accounts

- Status: Implemented
- Date: 2026-12-06, revised 2026-12-07
- Depends on: [ADR 0006](0006-intent-level-account-setup.md) (account setup),
  [ADR 0008](0008-intent-level-transactions.md) (recording transactions), and
  [ADR 0013](0013-users-and-per-user-databases.md) (one database per user)
- Amends: ADR 0006 (co-owners and their share balances), ADR 0008 (expenses
  and incomes on a joint account are split), ADR 0016 (a co-owner cannot be
  deleted), ADR 0017 (an edit splits again), and ADR 0018 (the flow of an
  entry on a share balance)
- Related: Issue: logicorg/ivfs#116

## Context

A joint account holds money that is only partly the person's. Today the only
way to keep it out of their net worth and cashflow is to record a share of
every expense by hand, which leaves the account's balance different from the
bank's.

Each user has their own database (ADR 0013), so a joint account is never
shared between users: each co-owner tracks it in their own books, if at all.

## Decision

### The model

A joint account is recorded at the full amounts the bank shows. Each co-owner
has a **share balance** under it: a liability holding what the account owes
them. It is their contributions, minus their part of shared spending, minus
what they spent alone, as a partner's capital account does. The person's own
part is what is left: the account's balances minus the share balances.

The account is settled on those balances, not by halving what is in it. A
refund a co-owner owes and the person waives is recorded as a gift (example 4),
so nothing is lost silently.

### Co-owners and the ratio

`OpenAccount` takes an optional list of co-owners, each a counterparty name
(retrieved or created, as in ADR 0008) and a share, such as `0.5`:

- each share is above 0, and together they are below 1: the person's share is
  the rest;
- the list is fixed when the account is created and never updated. A different
  ratio means settling the account and opening a new one;
- the types `bank`, `card`, and `cash` may have co-owners. The others are
  refused with `ErrInvalidParameter`, wrapped in a `ValidationError` so the
  workflow fails before writing anything and is not retried.

Co-owners live in `account.financial_account_co_owner` (`financial_account_id`,
`counterparty_id`, `share`), keyed on the first two. A trigger refuses
updates, the rows are deleted with their financial account, and the reference
to the counterparty is `RESTRICT`, so a co-owner cannot be deleted.

### Share balances

`OpenAccount` and `AddBalance` create, in each currency of the account and for
each co-owner, a liability ledger account named "Share: <counterparty>". Its
`counterparty_id` names the co-owner, so a share balance is told from the
account's own balances without reading its name, which a rename would break.
An opening balance is split by the ratio, like an income.

A share balance goes only with its account: deleting the joint account deletes
it, and closing, previewing the deletion of, or deleting one alone is refused.

### Splitting

`RecordExpense` and `RecordIncome` on a balance of a joint account take an
optional `ownedBy`, written below as one value. The API takes it as two
fields, `ownedByMe` and `ownedByCoOwnerId`, the co-owner's counterparty id,
since a single one would be a string that a co-owner's name could collide
with, or a value of two types. Setting both is refused, and so is a
counterparty that is not a co-owner of the balance's account.

| `ownedBy` | Postings, besides the balance |
| --- | --- |
| omitted | each co-owner's share balance gets their part, and "Expenses" or "Income" the rest, all with the category |
| `me` | "Expenses" or "Income" the full amount, as today |
| a co-owner | that co-owner's share balance the full amount. No category, refused if given |

So a co-owner's deposit is an income owned by them, and their withdrawal an
expense owned by them: neither is the person's income or expense. A co-owner's
part is rounded half-even to the currency's precision, and the person's part
takes the remainder, so the entry balances.

An expense of several lines is split line by line, after lines of one
category are merged, and each co-owner gets a posting per line, with its
category. A part that rounds to zero is not posted.

`RecordTransfer` is unchanged. Money the person moves in or out of a joint
account is theirs, so it moves their part only. A share balance is never split:
an expense recorded on it, such as a gift, is the person's.

Editing an entry (ADR 0017) splits it again with the account's ratio, which
never changes. The edit form reads `ownedBy` back from the postings: share
postings with a category are a shared amount, one without is owned by that
co-owner, and none is the person's. A line is the sum of its category's
postings, so it reads back exactly even when the person's part of it rounds
to zero. The database allows a category on a share balance, and on no other
account whose kind differs from the category's.

### Reports

Share balances are liabilities. Net worth (ADR 0015) and cashflow total
categories only on "Expenses" and "Income", so the category on a share
posting is not counted.
Cashflow's money borrowed and repaid leaves share balances out: a co-owner's
deposit or withdrawal is their money, not a debt of the person's.
For the same reason net worth takes share balances from what is held rather
than adding them to what is owed, so held is the person's part and owed only
their debts.

The API marks each posting and balance on a share balance with `coOwnerId`,
and lists each account's co-owners, with the counterparty id `ownedByCoOwnerId`
takes. The transactions page shows the full amount and, under it, the
person's part: what its "Expenses", "Income" and, for an opening balance,
"Opening balances" postings take. It shows the part only on an entry with a
share posting, and only when it differs from the amount, so a gift from a
share balance shows none.

The flow of an entry (ADR 0018) changes on a share balance:

- a share posting with a category is a co-owner's part of a shared amount,
  and is not counted as a balance, so a shared expense or income keeps its
  flow;
- a share posting without one is a balance. Against another balance of the
  account, and nothing else, it is all that co-owner's: an `expense` when
  their share is debited, as by a withdrawal, and an `income` when it is
  credited, as by a deposit.
  This is the one shape whose flow looks at sides, as the edit form does;
- an expense recorded on a share balance, such as a gift, is an `expense`,
  its share being its one balance;
- an opening balance, which also posts to "Opening balances", has no flow, as
  on any other account.

## Examples

Revolut Joint, a `bank` account in EUR, with Anna at `0.5`. Its balances are
"Cash" and "Share: Anna".

1. Anna puts in 500, and the person moves 500 from their own account.

   ```text
   RecordIncome{balance: Joint/Cash, ownedBy: Anna, amount: 500}
     Dr Joint/Cash 500             Cr Share: Anna 500
   RecordTransfer{from: Personal/Cash, to: Joint/Cash, amount: 500}
     Dr Joint/Cash 500             Cr Personal/Cash 500
   ```

2. Groceries for 100, shared.

   ```text
   RecordExpense{balance: Joint/Cash, category: Groceries, amount: 100}
     Dr Expenses 50 (Groceries)
     Dr Share: Anna 50 (Groceries) Cr Joint/Cash 100
   ```

   Cash 900, Anna's share 450, the person's part 450. Cashflow shows 50.

3. Anna buys herself shoes for 80.

   ```text
   RecordExpense{balance: Joint/Cash, ownedBy: Anna, amount: 80}
     Dr Share: Anna 80             Cr Joint/Cash 80
   ```

   Cash 820, Anna's share 370, the person's part 450.

4. They close the account and split the cash in half, 410 each. The person
   waives the 40 Anna owes for the shoes, then each takes their money out.

   ```text
   RecordExpense{balance: Share: Anna, category: Gifts, amount: 40}
     Dr Expenses 40 (Gifts)        Cr Share: Anna 40
   RecordExpense{balance: Joint/Cash, ownedBy: Anna, amount: 410}
     Dr Share: Anna 410            Cr Joint/Cash 410
   RecordTransfer{from: Joint/Cash, to: Personal/Cash, amount: 410}
     Dr Personal/Cash 410          Cr Joint/Cash 410
   ```

   Every balance of the joint account is zero, and it can be closed.

## Consequences

- An existing account cannot become joint, and a joint one cannot change its
  ratio: either is a new account, with the old one settled and closed.
- Deleting a joint account (ADR 0012) deletes its share balances and its
  co-owner rows with it.
- A share balance's sign shows who owes whom: below zero, the co-owner has
  spent more than they put in, and owes the person.

## Not covered

- Joint `brokerage`, `loan`, and `real_asset` accounts: splitting units and
  cost basis is a separate problem.
- Shared costs paid from the person's own account, which a co-owner owes back.
- Keeping a co-owner's books in step with the person's: each tracks their own.
