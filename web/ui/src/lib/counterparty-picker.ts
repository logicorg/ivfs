import type { Counterparty } from "@/api"

// sameName tells whether two counterparty names are the same one, compared as
// the gateway compares them: ignoring case and surrounding spaces.
function sameName(a: string, b: string): boolean {
  return a.trim().toLowerCase() === b.trim().toLowerCase()
}

// counterpartySuggestions are the names a counterparty field suggests, sorted.
export function counterpartySuggestions(counterparties: Counterparty[]): string[] {
  return counterparties.map((counterparty) => counterparty.name).sort((a, b) => a.localeCompare(b))
}

// newCounterpartyName is name, trimmed, when no counterparty has it yet and
// recording will create it; undefined when it is empty or already exists.
export function newCounterpartyName(counterparties: Counterparty[], name: string): string | undefined {
  const trimmed = name.trim()
  if (trimmed === "" || counterparties.some((counterparty) => sameName(counterparty.name, trimmed))) {
    return undefined
  }
  return trimmed
}
