import { describe, expect, it } from "vitest"

import type { AccountDeletionPreview } from "@/api"

import { describeDeletionPreview } from "./deletion-preview"
import { amountFormatter } from "./money"

describe("describeDeletionPreview", () => {
  const none: AccountDeletionPreview = { deletedEntries: 0, keptEntries: 0, deletedMovementGroups: 0, keptMovementGroups: 0 }
  const cases: { name: string; preview: AccountDeletionPreview; hidden?: boolean; want: string[] }[] = [
    { name: "an account without lines", preview: none, want: ["Nothing is recorded on it."] },
    {
      name: "entries and groups deleted",
      preview: { ...none, deletedEntries: 2, deletedMovementGroups: 1 },
      want: ["Deletes 2 journal entries and 1 movement group."],
    },
    {
      name: "a kept entry moving a balance",
      preview: {
        ...none,
        deletedEntries: 1,
        keptEntries: 1,
        strayAmounts: [{ currencyCode: "EUR", amount: "1200.5" }],
      },
      want: [
        "Deletes 1 journal entry.",
        "Keeps 1 journal entry: each also touches an account that stays, so only this side moves to the untracked accounts.",
        "Untracked accounts receives €1,200.50.",
      ],
    },
    {
      name: "a kept entry moving a balance off",
      preview: { ...none, keptEntries: 3, strayAmounts: [{ currencyCode: "EUR", amount: "-300" }] },
      want: [
        "Keeps 3 journal entries: each also touches an account that stays, so only this side moves to the untracked accounts.",
        "Untracked accounts receives -€300.00.",
      ],
    },
    {
      name: "a balance moving off in privacy mode",
      preview: { ...none, keptEntries: 1, strayAmounts: [{ currencyCode: "EUR", amount: "-300" }] },
      hidden: true,
      want: [
        "Keeps 1 journal entry: each also touches an account that stays, so only this side moves to the untracked accounts.",
        "Untracked accounts receives €****.",
      ],
    },
    {
      name: "units, kept exact",
      preview: { ...none, keptMovementGroups: 2, strayUnits: [{ assetId: 12, assetName: "ACME", units: "-0.000123" }] },
      want: [
        "Keeps 2 movement groups: each also touches an account that stays, so only this side moves to the untracked accounts.",
        "Untracked accounts receives -0.000123 ACME.",
      ],
    },
  ]

  for (const { name, preview, hidden = false, want } of cases) {
    it(name, () => {
      expect(describeDeletionPreview(preview, amountFormatter(hidden, "en-US"))).toEqual(want)
    })
  }
})
