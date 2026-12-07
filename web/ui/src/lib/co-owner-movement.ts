import * as z from "zod"

import type { Balance, ExpenseForm, IncomeForm } from "@/api"

import { startOfDay } from "./open-account"
import { positiveText } from "./trade"

// A Movement is a co-owner putting money into a joint account or taking it out.
export type Movement = "deposit" | "withdrawal"

// coOwnerMovementForm is the form as the person fills it in: ids are select
// values, so strings, and the date is a day, not an instant.
export const coOwnerMovementForm = z.object({
  coOwnerId: z.string().min(1, "Choose a co-owner"),
  balanceId: z.string().min(1, "Choose a balance"),
  amount: positiveText("100"),
  occurredOn: z.string(),
  description: z.string(),
})

export type CoOwnerMovementFormValues = z.infer<typeof coOwnerMovementForm>

// movementBalances are the balances a co-owner's money can move through: the
// account's own, open ones. A share balance only records whose money it is.
export function movementBalances(balances: Balance[]): Balance[] {
  return balances.filter((balance) => balance.coOwnerId === undefined && !balance.closed)
}

// A MovementRequest is the endpoint to call, by type, and its body.
export type MovementRequest = { type: "expense"; body: ExpenseForm } | { type: "income"; body: IncomeForm }

// newCoOwnerMovement is values as the gateway takes them. A deposit is an
// income and a withdrawal an expense, both owned by the co-owner, so the money
// is all theirs and carries no category, as the full form records it. It moves
// at the start of the chosen day, in the browser's time zone, or at now.
export function newCoOwnerMovement(
  movement: Movement,
  values: CoOwnerMovementFormValues,
  idempotencyKey: string,
  now: Date,
): MovementRequest {
  const body = {
    idempotencyKey,
    amount: values.amount,
    occurredAt: startOfDay(values.occurredOn) ?? now.toISOString(),
    description: values.description || undefined,
    balanceLedgerAccountId: Number(values.balanceId),
    ownedByCoOwnerId: Number(values.coOwnerId),
  }
  return movement === "deposit" ? { type: "income", body } : { type: "expense", body }
}
