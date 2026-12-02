import { describe, expect, it } from "vitest"

import type { ManualValue, ManualValueChanges, ManualValueForm } from "@/api"

import {
  manualValueChanges,
  manualValueForm,
  manualValueFormValues,
  newestFirst,
  newManualValue,
  valuePrecision,
  type ManualValueFormValues,
} from "./manual-values"

const stored: ManualValue = { id: 11, date: "2026-12-01", currencyId: 2, value: "231.4" }

describe("manualValueForm", () => {
  const cases: { name: string; values: ManualValueFormValues; wantErrors: string[] }[] = [
    { name: "a full form", values: { date: "2026-12-01", currencyId: "2", value: " 231.45 " }, wantErrors: [] },
    { name: "8 decimal places", values: { date: "2026-12-01", currencyId: "2", value: "0.12345678" }, wantErrors: [] },
    {
      name: "9 decimal places",
      values: { date: "2026-12-01", currencyId: "2", value: "0.123456789" },
      wantErrors: ["At most 8 decimal places"],
    },
    {
      name: "a value with a thousands separator",
      values: { date: "2026-12-01", currencyId: "2", value: "1,200" },
      wantErrors: ["A number such as 231.45"],
    },
    {
      name: "a negative value",
      values: { date: "2026-12-01", currencyId: "2", value: "-1" },
      wantErrors: ["A number such as 231.45"],
    },
    {
      name: "an empty form",
      values: { date: "", currencyId: "", value: "" },
      wantErrors: ["Choose a day", "Choose a currency", "A number such as 231.45"],
    },
  ]

  for (const { name, values, wantErrors } of cases) {
    it(name, () => {
      const result = manualValueForm.safeParse(values)
      expect(result.error?.issues.map((issue) => issue.message) ?? []).toEqual(wantErrors)
    })
  }
})

describe("manualValueFormValues", () => {
  const cases: { name: string; value?: ManualValue; want: ManualValueFormValues }[] = [
    { name: "a new value is today, with no currency", want: { date: "2026-12-02", currencyId: "", value: "" } },
    { name: "a stored value as it is", value: stored, want: { date: "2026-12-01", currencyId: "2", value: "231.4" } },
  ]

  for (const { name, value, want } of cases) {
    it(name, () => {
      expect(manualValueFormValues("2026-12-02", value)).toEqual(want)
    })
  }
})

describe("newManualValue", () => {
  it("sends the currency as an id and the value trimmed", () => {
    const want: ManualValueForm = { date: "2026-12-01", currencyId: 2, value: "231.45" }
    expect(newManualValue({ date: "2026-12-01", currencyId: "2", value: " 231.45 " })).toEqual(want)
  })
})

describe("manualValueChanges", () => {
  const cases: { name: string; values: ManualValueFormValues; want: ManualValueChanges }[] = [
    { name: "an untouched form", values: { date: "2026-12-01", currencyId: "2", value: "231.4" }, want: {} },
    { name: "the same value with trailing zeros", values: { date: "2026-12-01", currencyId: "2", value: "231.40" }, want: {} },
    {
      name: "every field changed",
      values: { date: "2026-12-03", currencyId: "1", value: " 240.1 " },
      want: { date: "2026-12-03", currencyId: 1, value: "240.1" },
    },
    { name: "only the value", values: { date: "2026-12-01", currencyId: "2", value: "0.5" }, want: { value: "0.5" } },
  ]

  for (const { name, values, want } of cases) {
    it(name, () => {
      expect(manualValueChanges(stored, values)).toEqual(want)
    })
  }
})

describe("newestFirst", () => {
  const value = (id: number, date: string): ManualValue => ({ id, date, currencyId: 2, value: "1" })

  const cases: { name: string; values: ManualValue[]; want: number[] }[] = [
    { name: "oldest first, as the gateway answers", values: [value(1, "2025-12-31"), value(2, "2026-01-02")], want: [2, 1] },
    { name: "no values", values: [], want: [] },
  ]

  for (const { name, values, want } of cases) {
    it(name, () => {
      expect(newestFirst(values).map((v) => v.id)).toEqual(want)
    })
  }
})

describe("valuePrecision", () => {
  const cases: { name: string; value: string; precision: number; want: number }[] = [
    { name: "fewer places than the currency", value: "231.4", precision: 2, want: 2 },
    { name: "a whole value", value: "231", precision: 2, want: 2 },
    { name: "more places than the currency", value: "0.00012345", precision: 2, want: 8 },
    { name: "a currency with none", value: "1500.5", precision: 0, want: 1 },
  ]

  for (const { name, value, precision, want } of cases) {
    it(name, () => {
      expect(valuePrecision(value, precision)).toBe(want)
    })
  }
})
