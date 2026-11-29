import * as z from "zod"

import type { Balance, ErrorModel, OpeningBalanceForm } from "@/api"

import { amountText, startOfDay } from "./open-account"

// openingBalanceForm is the form as the person fills it in: the date is a day,
// not an instant, and an empty one is now.
export const openingBalanceForm = z.object({
  amount: amountText.refine((amount) => amount !== "", "A number such as 1200.50, or 0 to remove it"),
  at: z.string(),
})

export type OpeningBalanceFormValues = z.infer<typeof openingBalanceForm>

// newOpeningBalanceForm is values as the gateway takes them. The opening
// balance holds from the start of the chosen day, in the browser's time zone.
export function newOpeningBalanceForm(values: OpeningBalanceFormValues): OpeningBalanceForm {
  return { amount: values.amount, at: startOfDay(values.at) }
}

// dayOf is an instant from the API as the date input shows it, the day it
// falls on in the browser's time zone.
export function dayOf(instant: string): string {
  const date = new Date(instant)
  const month = String(date.getMonth() + 1).padStart(2, "0")
  const day = String(date.getDate()).padStart(2, "0")
  return `${date.getFullYear()}-${month}-${day}`
}

// canHaveOpeningBalance is whether the page offers to set one: an open asset
// or liability other than a brokerage's Investments, whose holdings open
// through trades. A shared account, such as FX clearing, looks the same from
// here, and the gateway refuses it.
export function canHaveOpeningBalance(balance: Balance): boolean {
  const isBalanceKind = balance.kind === "asset" || balance.kind === "liability"
  const isInvestments = balance.kind === "asset" && balance.ledgerAccountName.toLowerCase() === "investments"
  return isBalanceKind && !isInvestments && !balance.closed
}

// isNoOpeningBalance is whether an error fetching the opening balance only
// says there is none, which the page shows as such rather than as a failure.
export function isNoOpeningBalance(error: unknown): boolean {
  return typeof error === "object" && error !== null && (error as ErrorModel).status === 404
}
