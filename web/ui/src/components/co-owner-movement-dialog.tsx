import { zodResolver } from "@hookform/resolvers/zod"
import { useMutation, useQueryClient } from "@tanstack/react-query"
import { useState } from "react"
import { Controller, useForm } from "react-hook-form"

import type { Balance, FinancialAccount } from "@/api"
import { recordExpenseMutation, recordIncomeMutation } from "@/api/@tanstack/react-query.gen"
import { ProblemMessages, SelectField, TextField } from "@/components/form-fields"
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
import {
  coOwnerMovementForm,
  movementBalances,
  newCoOwnerMovement,
  type CoOwnerMovementFormValues,
  type Movement,
} from "@/lib/co-owner-movement"

type DialogProps = {
  account: FinancialAccount
  balances: Balance[]
  movement: Movement
  open: boolean
  onOpenChange: (open: boolean) => void
}

// CoOwnerMovementDialog records a co-owner's deposit into a joint account, or
// their withdrawal from it, without the full form: it is the expense or income
// that co-owner owns, which is hard to find there.
export function CoOwnerMovementDialog({ account, balances, movement, open, onOpenChange }: DialogProps) {
  const deposit = movement === "deposit"
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {deposit ? "Deposit into" : "Withdrawal from"} {account.name} by a co-owner
          </DialogTitle>
          <DialogDescription>
            {deposit
              ? "Money a co-owner puts in is all theirs: it adds to their share, not yours."
              : "Money a co-owner takes out is all theirs: it comes off their share, not yours."}{" "}
            Money you move in or out is a transfer.
          </DialogDescription>
        </DialogHeader>
        {open && (
          <CoOwnerMovementForm
            account={account}
            balances={movementBalances(balances)}
            movement={movement}
            onDone={() => onOpenChange(false)}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}

type FormProps = {
  account: FinancialAccount
  balances: Balance[]
  movement: Movement
  onDone: () => void
}

function CoOwnerMovementForm({ account, balances, movement, onDone }: FormProps) {
  const queryClient = useQueryClient()
  // One key per opened form, so a retried submit records the movement once.
  const [idempotencyKey] = useState(() => crypto.randomUUID())
  const onlyCoOwner = account.coOwners.length === 1 ? account.coOwners[0] : undefined
  const onlyBalance = balances.length === 1 ? balances[0] : undefined
  const form = useForm<CoOwnerMovementFormValues>({
    resolver: zodResolver(coOwnerMovementForm),
    defaultValues: {
      coOwnerId: onlyCoOwner ? String(onlyCoOwner.counterpartyId) : "",
      balanceId: onlyBalance ? String(onlyBalance.ledgerAccountId) : "",
      amount: "",
      occurredOn: "",
      description: "",
    },
  })

  const onSuccess = () => {
    for (const _id of [
      "getAccountBalances",
      "getLedgerAccountBalance",
      "listJournalEntries",
      "getJournalEntry",
      "getCategoryTotals",
    ]) {
      void queryClient.invalidateQueries({ queryKey: [{ _id }] })
    }
    onDone()
  }
  const recordExpense = useMutation({ ...recordExpenseMutation(), onSuccess })
  const recordIncome = useMutation({ ...recordIncomeMutation(), onSuccess })
  const recording = movement === "deposit" ? recordIncome : recordExpense

  return (
    <form
      onSubmit={form.handleSubmit((values) => {
        const request = newCoOwnerMovement(movement, values, idempotencyKey, new Date())
        if (request.type === "income") {
          recordIncome.mutate({ body: request.body })
        } else {
          recordExpense.mutate({ body: request.body })
        }
      })}
    >
      <FieldGroup>
        {/* With one co-owner or one balance there is nothing to choose. */}
        {onlyCoOwner === undefined && (
          <Controller
            control={form.control}
            name="coOwnerId"
            render={({ field, fieldState }) => (
              <SelectField
                id="coOwnerId"
                label="Co-owner"
                value={field.value}
                onChange={field.onChange}
                options={account.coOwners.map((coOwner) => ({
                  value: String(coOwner.counterpartyId),
                  label: coOwner.name,
                }))}
                placeholder="Choose…"
                error={fieldState.error}
              />
            )}
          />
        )}
        {onlyBalance === undefined && (
          <Controller
            control={form.control}
            name="balanceId"
            render={({ field, fieldState }) => (
              <SelectField
                id="balanceId"
                label="Balance"
                value={field.value}
                onChange={field.onChange}
                options={balances.map((balance) => ({
                  value: String(balance.ledgerAccountId),
                  label: `${balance.ledgerAccountName} · ${balance.currencyCode}`,
                }))}
                placeholder="Choose…"
                error={fieldState.error}
              />
            )}
          />
        )}
        <TextField
          label={onlyBalance ? `Amount (${onlyBalance.currencyCode})` : "Amount"}
          placeholder="100"
          inputMode="decimal"
          autoComplete="off"
          error={form.formState.errors.amount}
          {...form.register("amount")}
        />
        <TextField
          label="Date"
          description="Now if left empty."
          type="date"
          error={form.formState.errors.occurredOn}
          {...form.register("occurredOn")}
        />
        <TextField
          label="Description"
          autoComplete="off"
          error={form.formState.errors.description}
          {...form.register("description")}
        />
        <ProblemMessages error={recording.error} />
      </FieldGroup>
      <DialogFooter className="mt-6">
        <Button type="submit" disabled={recording.isPending}>
          {movement === "deposit" ? "Record deposit" : "Record withdrawal"}
        </Button>
      </DialogFooter>
    </form>
  )
}
