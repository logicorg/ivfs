import { describe, expect, it } from "vitest"

import type { Balance } from "@/api"

import {
  coOwnerMovementForm,
  movementBalances,
  newCoOwnerMovement,
  type CoOwnerMovementFormValues,
  type Movement,
  type MovementRequest,
} from "./co-owner-movement"

const values: CoOwnerMovementFormValues = {
  coOwnerId: "7",
  balanceId: "12",
  amount: "100",
  occurredOn: "",
  description: "",
}

describe("coOwnerMovementForm", () => {
  const cases: { name: string; values: CoOwnerMovementFormValues; wantErrors: string[] }[] = [
    { name: "a deposit", values, wantErrors: [] },
    { name: "no co-owner chosen", values: { ...values, coOwnerId: "" }, wantErrors: ["coOwnerId"] },
    { name: "no balance chosen", values: { ...values, balanceId: "" }, wantErrors: ["balanceId"] },
    { name: "no amount", values: { ...values, amount: "" }, wantErrors: ["amount"] },
    { name: "a zero amount", values: { ...values, amount: "0" }, wantErrors: ["amount"] },
    { name: "a negative amount", values: { ...values, amount: "-5" }, wantErrors: ["amount"] },
  ]

  for (const { name, values, wantErrors } of cases) {
    it(name, () => {
      const result = coOwnerMovementForm.safeParse(values)
      expect(result.error?.issues.map((issue) => issue.path.join(".")) ?? []).toEqual(wantErrors)
    })
  }
})

describe("movementBalances", () => {
  const balance = (id: number, closed: boolean, coOwnerId?: number): Balance => ({
    balance: "0",
    closed,
    coOwnerId,
    currencyCode: "EUR",
    currencyId: 1,
    kind: coOwnerId === undefined ? "asset" : "liability",
    ledgerAccountId: id,
    ledgerAccountName: coOwnerId === undefined ? "Cash" : "Share: Anna",
  })

  it("keeps only the account's own open balances", () => {
    const got = movementBalances([balance(1, false), balance(2, false, 7), balance(3, true)])
    expect(got.map((b) => b.ledgerAccountId)).toEqual([1])
  })
})

describe("newCoOwnerMovement", () => {
  const now = new Date(2026, 11, 7, 15, 30)
  const cases: { name: string; movement: Movement; values: CoOwnerMovementFormValues; want: MovementRequest }[] = [
    {
      name: "a deposit as an income the co-owner owns, at now",
      movement: "deposit",
      values,
      want: {
        type: "income",
        body: {
          idempotencyKey: "key",
          amount: "100",
          occurredAt: now.toISOString(),
          balanceLedgerAccountId: 12,
          ownedByCoOwnerId: 7,
        },
      },
    },
    {
      name: "a withdrawal as an expense the co-owner owns, at the start of its day",
      movement: "withdrawal",
      values: { ...values, occurredOn: "2026-12-01", description: "Rent share" },
      want: {
        type: "expense",
        body: {
          idempotencyKey: "key",
          amount: "100",
          occurredAt: new Date(2026, 11, 1).toISOString(),
          description: "Rent share",
          balanceLedgerAccountId: 12,
          ownedByCoOwnerId: 7,
        },
      },
    },
  ]

  for (const { name, movement, values, want } of cases) {
    it(name, () => {
      expect(newCoOwnerMovement(movement, values, "key", now)).toEqual(want)
    })
  }
})
