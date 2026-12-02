import { describe, expect, it } from "vitest"

import { amountFormatter, formatAmount, maskAmount } from "./money"

describe("formatAmount", () => {
  const cases: { name: string; amount: string; code: string; precision?: number; want: string }[] = [
    { name: "cents padded to the currency's precision", amount: "1200.5", code: "EUR", precision: 2, want: "€1,200.50" },
    { name: "a currency without cents", amount: "1200", code: "JPY", precision: 0, want: "¥1,200" },
    { name: "a negative amount", amount: "-0.01", code: "USD", precision: 2, want: "-$0.01" },
    {
      name: "more digits than a JavaScript number keeps",
      amount: "12345678901234567.89",
      code: "USD",
      precision: 2,
      want: "$12,345,678,901,234,567.89",
    },
    { name: "Intl's precision when the currency's is unknown", amount: "3", code: "EUR", want: "€3.00" },
    { name: "a code Intl does not accept as a currency", amount: "1200.5", code: "USDT", precision: 2, want: "1,200.50 USDT" },
  ]

  for (const { name, amount, code, precision, want } of cases) {
    it(name, () => {
      expect(formatAmount(amount, code, precision, "en-US")).toBe(want)
    })
  }
})

describe("maskAmount", () => {
  const cases: { name: string; code: string; locale: string; want: string }[] = [
    { name: "a symbol before the number", code: "EUR", locale: "en-US", want: "€****" },
    { name: "a symbol after the number", code: "EUR", locale: "de-DE", want: "****\u00a0€" },
    { name: "a currency shown by its code", code: "CHF", locale: "en-US", want: "CHF\u00a0****" },
    { name: "a currency without cents", code: "JPY", locale: "en-US", want: "¥****" },
    { name: "a code Intl does not accept as a currency", code: "USDT", locale: "en-US", want: "**** USDT" },
    { name: "no code", code: "", locale: "en-US", want: "****" },
  ]

  for (const { name, code, locale, want } of cases) {
    it(name, () => {
      expect(maskAmount(code, locale)).toBe(want)
    })
  }
})

describe("amountFormatter", () => {
  const cases: { name: string; hidden: boolean; amount: string; code: string; precision?: number; want: string }[] = [
    { name: "shown", hidden: false, amount: "1200.5", code: "EUR", precision: 2, want: "€1,200.50" },
    { name: "hidden", hidden: true, amount: "1200.5", code: "EUR", precision: 2, want: "€****" },
    { name: "hidden, the sign too", hidden: true, amount: "-1200.5", code: "EUR", precision: 2, want: "€****" },
    { name: "hidden, the size too", hidden: true, amount: "0.01", code: "EUR", precision: 2, want: "€****" },
    { name: "hidden, an unknown code", hidden: true, amount: "-3", code: "USDT", want: "**** USDT" },
  ]

  for (const { name, hidden, amount, code, precision, want } of cases) {
    it(name, () => {
      expect(amountFormatter(hidden, "en-US")(amount, code, precision)).toBe(want)
    })
  }
})
