import { useState, type ComponentType, type ReactNode } from "react"
import { zodResolver } from "@hookform/resolvers/zod"
import { useMutation, useQueries, useQuery, useQueryClient } from "@tanstack/react-query"
import { Controller, useFieldArray, useForm } from "react-hook-form"

import type { NegativeHolding, RecordedTransaction, UpdatedTransaction } from "@/api"
import {
  getAccountBalancesOptions,
  listCategoriesOptions,
  listFinancialAccountsOptions,
  recordExpenseMutation,
  recordIncomeMutation,
  recordTransferMutation,
  updateExpenseMutation,
  updateIncomeMutation,
  updateTransferMutation,
} from "@/api/@tanstack/react-query.gen"
import { CounterpartyField } from "@/components/counterparty-field"
import { ProblemMessages, SelectField, TextField, type SelectOption } from "@/components/form-fields"
import { TagsField } from "@/components/tag-picker"
import { Button } from "@/components/ui/button"
import { FieldDescription, FieldGroup, FieldLegend, FieldSet } from "@/components/ui/field"
import { correctionOf } from "@/lib/correct-transaction"
import {
  balanceChoices,
  categoryChoices,
  crossesCurrencies,
  newTransaction,
  offers,
  ownedByCoOwner,
  pickers,
  recordTransactionForm,
  type Choice,
  type RecordTransactionFormValues,
  type TransactionType,
} from "@/lib/record-transaction"

const typeOptions: SelectOption[] = [
  { value: "expense", label: "Expense" },
  { value: "income", label: "Income" },
  { value: "transfer", label: "Transfer" },
]

type RecordTransactionFormProps = {
  // type fixes the transaction's type and hides the select; the person
  // chooses it when it is omitted.
  type?: TransactionType
  // correcting is the entry the form corrects, with the instant it occurred
  // at and its values as the form shows them; the form records a new
  // transaction without it.
  correcting?: { entryId: number; occurredAt: string; values: RecordTransactionFormValues }
  // onRecorded is given the holdings a correction left negative, none when
  // recording, and the type of the transaction recorded.
  onRecorded: (warnings: NegativeHolding[], type: TransactionType) => void
  // Footer holds the submit button, laid out as the form's container lays
  // out its actions.
  Footer: ComponentType<{ children: ReactNode }>
}

// RecordTransactionForm records an expense, an income, or a transfer, the
// type deciding which accounts each side offers (ADR 0008), or corrects an
// entry to one, whatever it was. It makes its idempotency key when it mounts,
// so a submit sent twice records the transaction once; remount it to record
// another. A correction sent twice makes the entry the same thing twice.
export function RecordTransactionForm({ type, correcting, onRecorded, Footer }: RecordTransactionFormProps) {
  const [idempotencyKey] = useState(() => crypto.randomUUID())
  const queryClient = useQueryClient()
  const accounts = useQuery(listFinancialAccountsOptions())
  const accountBalances = useQueries({
    queries: (accounts.data?.financialAccounts ?? []).map((account) =>
      getAccountBalancesOptions({ path: { id: account.id } }),
    ),
  })
  const categories = useQuery(listCategoriesOptions())
  const form = useForm<RecordTransactionFormValues>({
    resolver: zodResolver(recordTransactionForm),
    defaultValues: correcting?.values ?? {
      type: type ?? "expense",
      fromId: "",
      toId: "",
      amount: "",
      toAmount: "",
      occurredOn: "",
      description: "",
      counterparty: "",
      tagIds: [],
      splits: [],
      ownedBy: "",
    },
  })
  const splits = useFieldArray({ control: form.control, name: "splits" })

  const onSuccess = (result: RecordedTransaction | UpdatedTransaction) => {
    // A correction also takes the movements of an entry that was a trade, and
    // a transaction may have created its counterparty.
    for (const _id of [
      "listCounterparties",
      "getAccountBalances",
      "getLedgerAccountBalance",
      "listJournalEntries",
      "getJournalEntry",
      "getCategoryTotals",
      "listHoldings",
      "listHoldingMovements",
    ]) {
      void queryClient.invalidateQueries({ queryKey: [{ _id }] })
    }
    onRecorded("warnings" in result ? (result.warnings ?? []) : [], form.getValues("type"))
  }
  const recordExpense = useMutation({ ...recordExpenseMutation(), onSuccess })
  const recordIncome = useMutation({ ...recordIncomeMutation(), onSuccess })
  const recordTransfer = useMutation({ ...recordTransferMutation(), onSuccess })
  const updateExpense = useMutation({ ...updateExpenseMutation(), onSuccess })
  const updateIncome = useMutation({ ...updateIncomeMutation(), onSuccess })
  const updateTransfer = useMutation({ ...updateTransferMutation(), onSuccess })
  const recording = correcting
    ? { expense: updateExpense, income: updateIncome, transfer: updateTransfer }
    : { expense: recordExpense, income: recordIncome, transfer: recordTransfer }

  const balances = balanceChoices(
    accounts.data?.financialAccounts ?? [],
    accountBalances.flatMap((query) => (query.data ? [query.data] : [])),
  )
  const allCategories = categories.data?.categories ?? []
  const values = form.watch()
  const sides = pickers(values.type, balances, allCategories, values.fromId)
  const crossing = crossesCurrencies(values, balances)
  const expenseCategories = categoryChoices(allCategories, "expense")
  const mutation = recording[values.type]
  // An expense leaves its balance and an income reaches it; on a joint
  // account's own balance the person says who owns it.
  const balanceSide = values.type === "expense" ? "fromId" : values.type === "income" ? "toId" : undefined
  const coOwnersOf = (id: string) => balances.find((choice) => String(choice.id) === id)?.coOwners
  const coOwners = balanceSide && coOwnersOf(values[balanceSide])
  const coOwned = ownedByCoOwner(values.ownedBy) !== undefined
  // keepOwner clears an owner the newly chosen balance cannot have.
  const keepOwner = (side: "fromId" | "toId", id: string) => {
    if (side !== balanceSide || values.ownedBy === "") {
      return
    }
    const owners = coOwnersOf(id)
    const coOwner = ownedByCoOwner(values.ownedBy)
    if (!owners || (coOwner !== undefined && !owners.some((owner) => owner.id === coOwner))) {
      form.setValue("ownedBy", "")
    }
  }

  const submit = form.handleSubmit((submitted) => {
    if (crossing && submitted.toAmount === "") {
      form.setError("toAmount", { message: "The amount that arrives, in its currency" })
      return
    }
    if (correcting) {
      const path = { id: correcting.entryId }
      const correction = correctionOf(submitted, crossing, correcting.occurredAt)
      switch (correction.type) {
        case "expense":
          return updateExpense.mutate({ path, body: correction.body })
        case "income":
          return updateIncome.mutate({ path, body: correction.body })
        case "transfer":
          return updateTransfer.mutate({ path, body: correction.body })
      }
    }
    const request = newTransaction(submitted, idempotencyKey, crossing, new Date())
    switch (request.type) {
      case "expense":
        return recordExpense.mutate({ body: request.body })
      case "income":
        return recordIncome.mutate({ body: request.body })
      case "transfer":
        return recordTransfer.mutate({ body: request.body })
    }
  })

  return (
    <form onSubmit={submit}>
      <FieldGroup>
        {type === undefined && (
          <Controller
            control={form.control}
            name="type"
            render={({ field }) => (
              <SelectField
                id="type"
                label="Type"
                value={field.value}
                onChange={(chosen) => {
                  field.onChange(chosen as TransactionType)
                  form.resetField("fromId")
                  form.resetField("toId")
                  form.resetField("toAmount")
                  form.setValue("ownedBy", "")
                  splits.replace([])
                }}
                options={typeOptions}
              />
            )}
          />
        )}
        {!(coOwned && values.type === "income") && (
          <Controller
            control={form.control}
            name="fromId"
            render={({ field, fieldState }) => (
              <SelectField
                id="fromId"
                label={sides.from.label}
                value={field.value}
                onChange={(fromId) => {
                  field.onChange(fromId)
                  keepOwner("fromId", fromId)
                  // Only a choice the new one rules out is cleared, so the
                  // sides can be chosen in either order.
                  if (!offers(pickers(values.type, balances, allCategories, fromId).to, values.toId)) {
                    form.resetField("toId")
                  }
                }}
                options={choiceOptions(sides.from.choices)}
                placeholder="Choose…"
                error={fieldState.error}
              />
            )}
          />
        )}
        {!(coOwned && values.type === "expense") && (
          <Controller
            control={form.control}
            name="toId"
            render={({ field, fieldState }) => (
              <SelectField
                id="toId"
                label={sides.to.label}
                value={field.value}
                onChange={(toId) => {
                  field.onChange(toId)
                  keepOwner("toId", toId)
                }}
                options={choiceOptions(sides.to.choices)}
                placeholder="Choose…"
                error={fieldState.error}
              />
            )}
          />
        )}
        {coOwners && (
          <Controller
            control={form.control}
            name="ownedBy"
            render={({ field }) => (
              <SelectField
                id="ownedBy"
                label="Owned by"
                description={
                  coOwned
                    ? `All ${values.type === "expense" ? "spent" : "paid in"} by them, with no category: none of it is yours.`
                    : "Shared splits it by the account's shares."
                }
                // A select cannot hold an empty value, so shared has a name.
                value={field.value || "shared"}
                onChange={(ownedBy) => field.onChange(ownedBy === "shared" ? "" : ownedBy)}
                options={[
                  { value: "shared", label: "Shared" },
                  { value: "me", label: "Me" },
                  ...coOwners.map((owner) => ({ value: String(owner.id), label: owner.name })),
                ]}
              />
            )}
          />
        )}
        <TextField
          label={crossing ? "Amount that leaves" : "Amount"}
          placeholder="12.50"
          inputMode="decimal"
          error={form.formState.errors.amount}
          {...form.register("amount")}
        />
        {crossing && (
          <TextField
            label="Amount that arrives"
            description="What the destination receives, in its currency. A charge is the exchange's fee."
            placeholder="13.60"
            inputMode="decimal"
            error={form.formState.errors.toAmount}
            {...form.register("toAmount")}
          />
        )}
        {values.type !== "income" && !(coOwned && values.type === "expense") && (
          <FieldSet>
            <FieldLegend variant="label">{values.type === "expense" ? "Split" : "Charges"}</FieldLegend>
            <FieldDescription>
              {values.type === "expense"
                ? "Parts spent on other categories. The category above gets the rest."
                : "What moving the money cost, such as an instalment's interest, out of the amount that leaves. The destination gets the rest."}
            </FieldDescription>
            {splits.fields.map((row, index) => (
              <div key={row.id} className="flex items-start gap-2">
                <div className="flex-1">
                  <Controller
                    control={form.control}
                    name={`splits.${index}.categoryId`}
                    render={({ field, fieldState }) => (
                      <SelectField
                        id={`splits.${index}.categoryId`}
                        label="Category"
                        value={field.value}
                        onChange={field.onChange}
                        options={choiceOptions(expenseCategories)}
                        placeholder="Choose…"
                        error={fieldState.error}
                      />
                    )}
                  />
                </div>
                <div className="flex-1">
                  <TextField
                    label="Amount"
                    placeholder={values.type === "expense" ? "4.50" : "800"}
                    inputMode="decimal"
                    error={form.formState.errors.splits?.[index]?.amount}
                    {...form.register(`splits.${index}.amount`)}
                  />
                </div>
                <Button type="button" variant="ghost" size="sm" className="mt-7" onClick={() => splits.remove(index)}>
                  Remove
                </Button>
              </div>
            ))}
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="self-start"
              // Between currencies the one charge is the exchange's fee.
              disabled={crossing && splits.fields.length > 0}
              onClick={() => splits.append({ categoryId: "", amount: "" })}
            >
              {values.type === "expense" ? "Split off a part" : "Add a charge"}
            </Button>
          </FieldSet>
        )}
        <TextField
          label="Date"
          description={correcting ? "Unchanged if left empty." : "Now if left empty."}
          type="date"
          error={form.formState.errors.occurredOn}
          {...form.register("occurredOn")}
        />
        <TextField
          label="Note"
          placeholder="Weekly shop"
          autoComplete="off"
          error={form.formState.errors.description}
          {...form.register("description")}
        />
        {values.type !== "transfer" && (
          <CounterpartyField
            label={values.type === "expense" ? "Paid to" : "Paid by"}
            placeholder={values.type === "expense" ? "Esselunga" : "ACME"}
            value={values.counterparty}
            clearing={correcting !== undefined}
            error={form.formState.errors.counterparty}
            {...form.register("counterparty")}
          />
        )}
        <Controller
          control={form.control}
          name="tagIds"
          render={({ field }) => <TagsField value={field.value} onChange={field.onChange} />}
        />
        <ProblemMessages error={mutation.error} />
      </FieldGroup>
      <Footer>
        <Button type="submit" disabled={mutation.isPending}>
          {correcting ? "Save" : "Record"}
        </Button>
      </Footer>
    </form>
  )
}

// choiceOptions shows each balance with its currency, which decides what the
// other side may be. A category has none.
function choiceOptions(choices: Choice[]): SelectOption[] {
  return choices.map((choice) => ({
    value: String(choice.id),
    label: choice.currencyCode ? `${choice.label} · ${choice.currencyCode}` : choice.label,
    depth: choice.depth,
  }))
}
