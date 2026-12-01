import { describe, expect, it } from "vitest"

import type { Counterparty } from "@/api"

import { counterpartySuggestions, newCounterpartyName } from "./counterparty-picker"

const esselunga: Counterparty = { id: 1, name: "Esselunga" }
const acme: Counterparty = { id: 2, name: "ACME" }

describe("counterpartySuggestions", () => {
  const cases: { name: string; counterparties: Counterparty[]; want: string[] }[] = [
    { name: "none", counterparties: [], want: [] },
    { name: "sorted by name", counterparties: [esselunga, acme], want: ["ACME", "Esselunga"] },
  ]
  for (const { name, counterparties, want } of cases) {
    it(name, () => {
      expect(counterpartySuggestions(counterparties)).toEqual(want)
    })
  }
})

describe("newCounterpartyName", () => {
  const cases: { name: string; counterparties: Counterparty[]; typed: string; want: string | undefined }[] = [
    { name: "nothing typed", counterparties: [esselunga], typed: "", want: undefined },
    { name: "only spaces", counterparties: [esselunga], typed: "   ", want: undefined },
    { name: "an existing one", counterparties: [esselunga], typed: "Esselunga", want: undefined },
    { name: "an existing one in another case", counterparties: [esselunga], typed: "esselunga", want: undefined },
    { name: "an existing one with spaces around it", counterparties: [esselunga], typed: " Esselunga ", want: undefined },
    { name: "a new one", counterparties: [esselunga], typed: "Coop", want: "Coop" },
    { name: "a new one, trimmed", counterparties: [], typed: "  Coop ", want: "Coop" },
    { name: "a name containing an existing one", counterparties: [esselunga], typed: "Esselunga Milano", want: "Esselunga Milano" },
  ]
  for (const { name, counterparties, typed, want } of cases) {
    it(name, () => {
      expect(newCounterpartyName(counterparties, typed)).toBe(want)
    })
  }
})
