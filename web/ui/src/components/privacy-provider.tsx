import { createContext, useContext, useMemo, useState, type ReactNode } from "react"

import { amountFormatter, type AmountFormat } from "@/lib/money"
import { parsePrivacy, privacyStorageKey, storedPrivacy } from "@/lib/privacy"

const PrivacyContext = createContext<{ hidden: boolean; setHidden: (hidden: boolean) => void } | null>(null)

// PrivacyProvider holds privacy mode, which masks every amount on screen, say
// for a screen shared on a call. Units stay: the reader chose to show them,
// knowing they and a public price give a value away.
export function PrivacyProvider({ children }: { children: ReactNode }) {
  const [hidden, setHiddenState] = useState(() => parsePrivacy(readStored()))

  const setHidden = (next: boolean) => {
    try {
      localStorage.setItem(privacyStorageKey, storedPrivacy(next))
    } catch {
      // Storage can be off, as in some private windows; the choice then lasts
      // until the page reloads.
    }
    setHiddenState(next)
  }

  return <PrivacyContext value={{ hidden, setHidden }}>{children}</PrivacyContext>
}

export function usePrivacy() {
  const context = useContext(PrivacyContext)
  if (!context) {
    throw new Error("usePrivacy needs a PrivacyProvider above it; main.tsx renders one around the app.")
  }
  return context
}

// useFormatAmount is the AmountFormat every screen shows amounts with, so
// none forgets privacy mode.
export function useFormatAmount(): AmountFormat {
  const { hidden } = usePrivacy()
  return useMemo(() => amountFormatter(hidden), [hidden])
}

function readStored(): string | null {
  try {
    return localStorage.getItem(privacyStorageKey)
  } catch {
    return null
  }
}
