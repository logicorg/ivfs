# ADR 0023: Transfers in

- Status: Implemented
- Date: 2026-12-01
- Depends on: [ADR 0004](0004-position-subledger.md) (movement kinds),
  [ADR 0006](0006-intent-level-account-setup.md) (shared equity accounts), and
  [ADR 0009](0009-intent-level-investments.md) (`RecordInvestment`)
- Amends: ADR 0004 (a `transfer_in` kind; opening holdings are no longer
  trades), ADR 0006 (a "Contributions" account), and ADR 0009 (a
  `transferIn` kind)
- Related: Issue: logicorg/ivfs#89

## Context

Units held before tracking started, or moved in from an account IVFS does not
track, had no good home. A buy takes cash the account never had, and an
`adjustment` leaves the units without a cost basis and gives no way to add one.
Their cost is often known, but not always.

## Decision

A `transfer_in` position movement adds units that arrive from outside IVFS. It
has one leg, which adds units, and a holding may have several.

`RecordInvestment` gains the `transferIn` kind:

| Cost | Entry | Movement |
| --- | --- | --- |
| known | debit "Investments", credit the source's equity account | `transfer_in`, basis the cost |
| unknown | none | `transfer_in`, no basis |

The source picks the equity account:

| Source | Account |
| --- | --- |
| `opening` | "Opening balances": held before tracking started |
| `contribution` | "Contributions": moved in from an untracked account |

"Contributions" is a reserved equity account per currency, like "Opening
balances", created by retrieve-or-insert on first use.

Rules:

- A movement has a basis exactly when it has an entry. The basis is above
  zero, as a posting is, so a free holding is recorded at an unknown cost. The
  input, the movement and entry checks, and a database constraint all enforce
  this.
- Without a cost, tags are refused (no entry carries them), and currency and
  source are ignored.
- The account needs an "Investments" balance, so the units can be sold.
- A transfer in is not updated: it is deleted (its entry, or the movement when
  there is none) and recorded again. Its entry can still be corrected into
  another kind, such as a buy.

The HTTP endpoint is `POST /api/investments/transfers-in`, and the investments
page has a "Transfer in" dialog.

## Consequences

- A transfer in of unknown cost makes the holding's basis unknown, and so its
  average cost and later gains, until the holding is sold down to zero or the
  transfer in is recorded again with a cost. "Investments" leaves those units
  out.
- One idempotency key sent once with a cost and once without records twice:
  the entry and the movement keep their keys in different places.
- A ledger account named "Contributions" with no financial account, created
  before this change, is now reserved.

## Not covered

- Transfers out to an untracked account.
- Carrying a basis across a `transfer` between two tracked accounts.
