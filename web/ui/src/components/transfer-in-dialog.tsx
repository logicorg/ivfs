import { useState } from "react"
import { zodResolver } from "@hookform/resolvers/zod"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Controller, useForm, useWatch } from "react-hook-form"

import {
  createAssetMutation,
  getAccountBalancesOptions,
  listAssetsOptions,
  listFinancialAccountsOptions,
  transferInAssetMutation,
} from "@/api/@tanstack/react-query.gen"
import { ProblemMessages, SelectField, TextField, type SelectOption } from "@/components/form-fields"
import { TagsField } from "@/components/tag-picker"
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
import { assetKinds, assetLabel, newAsset, newAssetForm, tradeCurrencies } from "@/lib/trade"
import {
  hasCost,
  newTransferIn,
  transferInForm,
  transferInSources,
  type TransferInFormValues,
} from "@/lib/transfer-in"

type DialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
}

// TransferInDialog records units of an asset that arrive from outside IVFS,
// such as those held before tracking started, creating the asset first when it
// is new.
export function TransferInDialog({ open, onOpenChange }: DialogProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Transfer in</DialogTitle>
          <DialogDescription>
            Units of an asset that arrive from outside IVFS, at their cost when it is known.
          </DialogDescription>
        </DialogHeader>
        {open && <RecordTransferInForm onDone={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  )
}

// RecordTransferInForm makes the idempotency key when it mounts, once per
// opening of the dialog, so a submit sent twice records the transfer in once.
function RecordTransferInForm({ onDone }: { onDone: () => void }) {
  const [idempotencyKey] = useState(() => crypto.randomUUID())
  const queryClient = useQueryClient()
  const accounts = useQuery(listFinancialAccountsOptions())
  const assets = useQuery(listAssetsOptions())
  const form = useForm<TransferInFormValues>({
    resolver: zodResolver(transferInForm),
    defaultValues: {
      financialAccountId: "",
      assetId: "",
      assetName: "",
      assetTicker: "",
      assetKind: "",
      units: "",
      amount: "",
      currencyCode: "",
      source: "opening",
      occurredOn: "",
      description: "",
      tagIds: [],
    },
  })
  const [financialAccountId, assetId, amount] = useWatch({
    control: form.control,
    name: ["financialAccountId", "assetId", "amount"],
  })
  const balances = useQuery({
    ...getAccountBalancesOptions({ path: { id: Number(financialAccountId) } }),
    enabled: financialAccountId !== "",
  })

  const invalidate = (...ids: string[]) => {
    for (const _id of ids) {
      void queryClient.invalidateQueries({ queryKey: [{ _id }] })
    }
  }
  // A new asset is created even when the transfer in then fails; trying again
  // finds it by name rather than making another.
  const createAsset = useMutation({ ...createAssetMutation(), onSuccess: () => invalidate("listAssets") })
  const transferIn = useMutation({
    ...transferInAssetMutation(),
    onSuccess: () =>
      invalidate(
        "listHoldings",
        "listHoldingMovements",
        "getAccountBalances",
        "getLedgerAccountBalance",
        "listJournalEntries",
        // Unlike a buy, no cash leaves for the units, so net worth grows.
        "getNetWorthSeries",
      ),
  })

  const submit = form.handleSubmit(async (values) => {
    try {
      const id =
        values.assetId === newAsset
          ? (await createAsset.mutateAsync({ body: newAssetForm(values) })).id
          : Number(values.assetId)
      await transferIn.mutateAsync({ body: newTransferIn(values, id, idempotencyKey, new Date()) })
    } catch {
      return
    }
    onDone()
  })

  const accountOptions: SelectOption[] = (accounts.data?.financialAccounts ?? [])
    .filter((account) => !account.closed)
    .sort((a, b) => a.name.localeCompare(b.name))
    .map((account) => ({ value: String(account.id), label: `${account.name} · ${account.institutionName}` }))
  const currencyOptions: SelectOption[] = tradeCurrencies(balances.data?.balances ?? []).map((code) => ({
    value: code,
    label: code,
  }))
  const assetOptions: SelectOption[] = [
    ...[...(assets.data?.assets ?? [])]
      .sort((a, b) => a.name.localeCompare(b.name))
      .map((asset) => ({ value: String(asset.id), label: assetLabel(asset) })),
    { value: newAsset, label: "New asset…" },
  ]
  const cost = hasCost({ amount })
  const pending = createAsset.isPending || transferIn.isPending

  return (
    <form onSubmit={submit}>
      <FieldGroup>
        <Controller
          control={form.control}
          name="financialAccountId"
          render={({ field, fieldState }) => (
            <SelectField
              id="financialAccountId"
              label="Account"
              description="A brokerage account, with an Investments balance."
              value={field.value || undefined}
              onChange={(id) => {
                field.onChange(id)
                form.resetField("currencyCode")
              }}
              options={accountOptions}
              placeholder="Choose…"
              error={fieldState.error}
            />
          )}
        />
        <Controller
          control={form.control}
          name="assetId"
          render={({ field, fieldState }) => (
            <SelectField
              id="assetId"
              label="Asset"
              value={field.value || undefined}
              onChange={field.onChange}
              options={assetOptions}
              placeholder="Choose…"
              error={fieldState.error}
            />
          )}
        />
        {assetId === newAsset && (
          <>
            <TextField
              label="Asset name"
              placeholder="Vanguard FTSE All-World"
              autoComplete="off"
              error={form.formState.errors.assetName}
              {...form.register("assetName")}
            />
            <div className="flex items-start gap-2">
              <div className="flex-1">
                <TextField
                  label="Ticker"
                  placeholder="VWCE"
                  autoComplete="off"
                  error={form.formState.errors.assetTicker}
                  {...form.register("assetTicker")}
                />
              </div>
              <div className="flex-1">
                <Controller
                  control={form.control}
                  name="assetKind"
                  render={({ field, fieldState }) => (
                    <SelectField
                      id="assetKind"
                      label="Kind"
                      value={field.value || undefined}
                      onChange={field.onChange}
                      options={assetKinds}
                      placeholder="Choose…"
                      error={fieldState.error}
                    />
                  )}
                />
              </div>
            </div>
          </>
        )}
        <div className="flex items-start gap-2">
          <div className="flex-1">
            <TextField
              label="Units"
              placeholder="10"
              inputMode="decimal"
              error={form.formState.errors.units}
              {...form.register("units")}
            />
          </div>
          <div className="flex-1">
            <TextField
              label="Cost"
              description="For all the units, fees included. Leave empty when unknown: then no entry is booked, nor tags kept."
              placeholder="900.00"
              inputMode="decimal"
              error={form.formState.errors.amount}
              {...form.register("amount")}
            />
          </div>
        </div>
        {cost && (
          <>
            <Controller
              control={form.control}
              name="currencyCode"
              render={({ field, fieldState }) => (
                <SelectField
                  id="currencyCode"
                  label="Cost in"
                  description="The account's Investments holds the cost in this currency."
                  value={field.value || undefined}
                  onChange={field.onChange}
                  options={currencyOptions}
                  placeholder={financialAccountId === "" ? "Choose an account first" : "Choose…"}
                  error={fieldState.error}
                />
              )}
            />
            <Controller
              control={form.control}
              name="source"
              render={({ field, fieldState }) => (
                <SelectField
                  id="source"
                  label="The units were"
                  description="Booked against Opening balances or Contributions."
                  value={field.value || undefined}
                  onChange={field.onChange}
                  options={transferInSources}
                  placeholder="Choose…"
                  error={fieldState.error}
                />
              )}
            />
          </>
        )}
        <TextField
          label="Date"
          description="Now if left empty."
          type="date"
          error={form.formState.errors.occurredOn}
          {...form.register("occurredOn")}
        />
        <TextField
          label="Note"
          placeholder="Held before tracking"
          autoComplete="off"
          error={form.formState.errors.description}
          {...form.register("description")}
        />
        {cost && (
          <Controller
            control={form.control}
            name="tagIds"
            render={({ field }) => <TagsField value={field.value} onChange={field.onChange} />}
          />
        )}
        <ProblemMessages error={createAsset.error ?? transferIn.error} />
      </FieldGroup>
      <DialogFooter className="mt-6">
        <Button type="submit" disabled={pending}>
          Transfer in
        </Button>
      </DialogFooter>
    </form>
  )
}
