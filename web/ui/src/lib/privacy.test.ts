import { describe, expect, it } from "vitest"

import { parsePrivacy, storedPrivacy } from "./privacy"

describe("parsePrivacy", () => {
  const cases: { name: string; stored: string | null; want: boolean }[] = [
    { name: "nothing stored", stored: null, want: false },
    { name: "on", stored: "on", want: true },
    { name: "off", stored: "off", want: false },
    { name: "an unknown value", stored: "true", want: false },
    { name: "a value in the wrong case", stored: "On", want: false },
  ]

  for (const { name, stored, want } of cases) {
    it(name, () => {
      expect(parsePrivacy(stored)).toBe(want)
    })
  }
})

describe("storedPrivacy", () => {
  for (const hidden of [true, false]) {
    it(`round-trips ${hidden}`, () => {
      expect(parsePrivacy(storedPrivacy(hidden))).toBe(hidden)
    })
  }
})
