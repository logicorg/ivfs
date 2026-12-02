import * as z from "zod"

import type { ManualValue, ManualValueChanges, ManualValueForm } from "@/api"

import { compareDecimals } from "./decimal"

// maxDecimalPlaces is how many the gateway stores; it refuses a value with
// more rather than round it.
const maxDecimalPlaces = 8

// manualValueForm is the form as the person fills it in: every field a
// string, the currency's id included, since a select holds strings.
export const manualValueForm = z.object({
  date: z.string().min(1, "Choose a day"),
  currencyId: z.string().min(1, "Choose a currency"),
  value: z
    .string()
    .trim()
    .regex(/^[0-9]+(\.[0-9]+)?$/, "A number such as 231.45")
    .refine((value) => (value.split(".")[1]?.length ?? 0) <= maxDecimalPlaces, `At most ${maxDecimalPlaces} decimal places`),
})

export type ManualValueFormValues = z.infer<typeof manualValueForm>

// manualValueFormValues fills the form with value, to edit it, or with today
// and nothing else, to enter a new one: the currency has no default, so it is
// always a choice.
export function manualValueFormValues(today: string, value?: ManualValue): ManualValueFormValues {
  if (!value) {
    return { date: today, currencyId: "", value: "" }
  }
  return { date: value.date, currencyId: String(value.currencyId), value: value.value }
}

// newManualValue is the body that enters the value typed in.
export function newManualValue(values: ManualValueFormValues): ManualValueForm {
  return { date: values.date, currencyId: Number(values.currencyId), value: values.value.trim() }
}

// manualValueChanges is the body that makes value what the edit form holds,
// with only the fields that differ, so saving an untouched form changes
// nothing. A value typed with other trailing zeros, such as 231.40 for 231.4,
// is the same value.
export function manualValueChanges(value: ManualValue, values: ManualValueFormValues): ManualValueChanges {
  const changes: ManualValueChanges = {}
  if (values.date !== value.date) {
    changes.date = values.date
  }
  if (Number(values.currencyId) !== value.currencyId) {
    changes.currencyId = Number(values.currencyId)
  }
  const typed = values.value.trim()
  if (compareDecimals(typed, value.value) !== 0) {
    changes.value = typed
  }
  return changes
}

// newestFirst is values with the latest day first, as the asset page lists
// them; the gateway answers oldest first. Days are ISO dates, so they sort as
// text.
export function newestFirst(values: ManualValue[]): ManualValue[] {
  return [...values].sort((a, b) => b.date.localeCompare(a.date))
}

// valuePrecision is how many decimal places show value as entered: the
// currency's, or more when it was entered with more, such as a crypto price,
// so no digit typed in is rounded away.
export function valuePrecision(value: string, currencyPrecision: number): number {
  return Math.max(currencyPrecision, value.split(".")[1]?.length ?? 0)
}
