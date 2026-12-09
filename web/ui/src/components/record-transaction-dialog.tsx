import type { ReactNode } from "react"
import { toast } from "sonner"

import { RecordTransactionForm } from "@/components/record-transaction-form"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { recordedMessages } from "@/lib/record-transaction"

type DialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
}

// RecordTransactionDialog records a transaction of any type, chosen in the
// dialog. The form mounts per opening, so each opening records one; the
// dialog closes on success and a toast says what was recorded.
export function RecordTransactionDialog({ open, onOpenChange }: DialogProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Record a transaction</DialogTitle>
          <DialogDescription>Money spent, earned, or moved between your balances.</DialogDescription>
        </DialogHeader>
        {open && (
          <RecordTransactionForm
            onRecorded={(_warnings, type) => {
              onOpenChange(false)
              toast.success(recordedMessages[type])
            }}
            Footer={Footer}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}

function Footer({ children }: { children: ReactNode }) {
  return <DialogFooter className="mt-6">{children}</DialogFooter>
}
