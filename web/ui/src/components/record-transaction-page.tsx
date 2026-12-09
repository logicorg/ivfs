import { useState, type ReactNode } from "react"
import { toast } from "sonner"

import { RecordTransactionForm } from "@/components/record-transaction-form"
import { recordedMessages, type TransactionType } from "@/lib/record-transaction"

const copy: Record<TransactionType, { title: string; description: string }> = {
  expense: {
    title: "Record an expense",
    description: "Money spent from one of your balances, filed under a category.",
  },
  income: {
    title: "Record an income",
    description: "Money received into one of your balances, filed under a category.",
  },
  transfer: {
    title: "Record a transfer",
    description: "Money moved between two of your balances, in one currency or across two.",
  },
}

// RecordTransactionPage records transactions of one type, one after another:
// each recording remounts the form, which clears it and makes a new
// idempotency key for the next, and confirms it with a toast, since the
// cleared form alone looks the same as one never sent.
export function RecordTransactionPage({ type }: { type: TransactionType }) {
  const [recorded, setRecorded] = useState(0)
  const { title, description } = copy[type]

  return (
    <div className="flex max-w-md flex-col gap-6">
      <div className="flex flex-col gap-1">
        <h1 className="text-2xl font-semibold">{title}</h1>
        <p className="text-muted-foreground">{description}</p>
      </div>
      <RecordTransactionForm
        key={recorded}
        type={type}
        onRecorded={() => {
          toast.success(recordedMessages[type])
          setRecorded((count) => count + 1)
        }}
        Footer={Footer}
      />
    </div>
  )
}

function Footer({ children }: { children: ReactNode }) {
  return <div className="mt-6 flex justify-end">{children}</div>
}
