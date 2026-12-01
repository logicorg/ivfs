import * as z from "zod"

import type { TransferInForm } from "@/api"

import { compareDecimals } from "./decimal"
import { startOfDay } from "./open-account"
import { sentTagIds, tagIdsField } from "./tags"
import { checkNewAsset, decimal, optionalText, positiveText } from "./trade"

export const transferInSources: { value: NonNullable<TransferInForm["source"]>; label: string }[] = [
  { value: "opening", label: "Held before tracking started" },
  { value: "contribution", label: "Moved in from an untracked account" },
]

// transferInForm is units arriving from outside IVFS as the person fills them
// in: ids as the selects hold them, an empty input as an empty string, and the
// date as a day. The currency and the source count only with a cost, as
// nothing is booked without one.
export const transferInForm = z
  .object({
    financialAccountId: z.string().min(1, "Choose one"),
    assetId: z.string().min(1, "Choose one"),
    assetName: z.string().trim(),
    assetTicker: z.string().trim(),
    assetKind: z.string(),
    units: positiveText("10"),
    amount: optionalText("900.00"),
    currencyCode: z.string(),
    source: z.string(),
    occurredOn: z.string(),
    description: z.string().trim(),
    tagIds: tagIdsField,
  })
  .superRefine(checkNewAsset)
  .superRefine((form, context) => {
    if (!hasCost(form)) {
      return
    }
    if (form.currencyCode === "") {
      context.addIssue({ code: "custom", message: "Choose one, as a cost is given", path: ["currencyCode"] })
    }
    if (!transferInSources.some((source) => source.value === form.source)) {
      context.addIssue({ code: "custom", message: "Choose one, as a cost is given", path: ["source"] })
    }
  })

export type TransferInFormValues = z.infer<typeof transferInForm>

// hasCost is whether the cost of the units is known. Zero is not a cost the
// ledger can book, so it counts as unknown, as the gateway counts it. The
// amount is trimmed as the schema trims it, so the dialog shows the fields a
// cost needs whenever the schema asks for them.
export function hasCost(values: Pick<TransferInFormValues, "amount">): boolean {
  const amount = values.amount.trim()
  return decimal.test(amount) && compareDecimals(amount, "0") > 0
}

// newTransferIn is values as the gateway takes them, for assetId, which is the
// new asset's once it is created. The currency, the source and the tags are
// sent only with a cost: without one no entry is written, and the gateway
// refuses tags it has nowhere to keep.
export function newTransferIn(
  values: TransferInFormValues,
  assetId: number,
  idempotencyKey: string,
  now: Date,
): TransferInForm {
  const cost = hasCost(values)
  return {
    idempotencyKey,
    financialAccountId: Number(values.financialAccountId),
    assetId,
    units: values.units,
    amount: cost ? values.amount : undefined,
    currencyCode: cost ? values.currencyCode : undefined,
    source: cost ? (values.source as TransferInForm["source"]) : undefined,
    occurredAt: startOfDay(values.occurredOn) ?? now.toISOString(),
    description: values.description || undefined,
    tagIds: cost ? sentTagIds(values.tagIds) : undefined,
  }
}
