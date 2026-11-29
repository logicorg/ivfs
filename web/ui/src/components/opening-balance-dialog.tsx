import { zodResolver } from "@hookform/resolvers/zod"
import { useMutation, useQueryClient } from "@tanstack/react-query"
import { useForm } from "react-hook-form"

import type { Balance, OpeningBalance } from "@/api"
import { setOpeningBalanceMutation } from "@/api/@tanstack/react-query.gen"
import { ProblemMessages, TextField } from "@/components/form-fields"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { FieldGroup } from "@/components/ui/field"
import { dayOf, newOpeningBalanceForm, openingBalanceForm, type OpeningBalanceFormValues } from "@/lib/opening-balance"

type OpeningBalanceDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  balance: Balance
  // current is the opening balance there is, none if there is none.
  current?: OpeningBalance
}

// OpeningBalanceDialog sets a balance's opening balance, or changes the one it
// has in place (ADR 0006). Its date must come before every other entry on the
// balance, which the gateway checks.
export function OpeningBalanceDialog({ open, onOpenChange, balance, current }: OpeningBalanceDialogProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {current ? "Change" : "Set"} the opening balance of {balance.ledgerAccountName}
          </DialogTitle>
          <DialogDescription>
            {balance.kind === "liability" ? "What was owed" : "What it held"} before its first entry. 0 removes it.
          </DialogDescription>
        </DialogHeader>
        {open && <OpeningBalanceForm balance={balance} current={current} onDone={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  )
}

function OpeningBalanceForm({ balance, current, onDone }: Omit<OpeningBalanceDialogProps, "open" | "onOpenChange"> & { onDone: () => void }) {
  const queryClient = useQueryClient()
  const form = useForm<OpeningBalanceFormValues>({
    resolver: zodResolver(openingBalanceForm),
    defaultValues: { amount: current?.amount ?? "", at: current ? dayOf(current.at) : "" },
  })
  const set = useMutation({
    ...setOpeningBalanceMutation(),
    onSuccess: () => {
      // The entry, the balance, its statement, and every total that includes
      // it change.
      for (const _id of ["getOpeningBalance", "getLedgerAccountBalance", "listJournalEntries", "getAccountBalances", "getNetWorthSeries"]) {
        void queryClient.invalidateQueries({ queryKey: [{ _id }] })
      }
      onDone()
    },
  })

  return (
    <form
      onSubmit={form.handleSubmit((values) =>
        set.mutate({ path: { id: balance.ledgerAccountId }, body: newOpeningBalanceForm(values) }),
      )}
    >
      <FieldGroup>
        <TextField
          label={balance.kind === "liability" ? "Owed" : "Balance"}
          placeholder="0"
          inputMode="decimal"
          autoComplete="off"
          error={form.formState.errors.amount}
          {...form.register("amount")}
        />
        <TextField
          label="As of"
          description="Today if left empty. It must come before every other entry on this balance."
          type="date"
          error={form.formState.errors.at}
          {...form.register("at")}
        />
        <ProblemMessages error={set.error} />
      </FieldGroup>
      <DialogFooter className="mt-6">
        <Button type="submit" disabled={set.isPending}>
          Save
        </Button>
      </DialogFooter>
    </form>
  )
}
