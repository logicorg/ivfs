import { zodResolver } from "@hookform/resolvers/zod"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Controller, useForm } from "react-hook-form"

import type { Asset, ManualValue } from "@/api"
import {
  createManualAssetValueMutation,
  deleteManualAssetValueMutation,
  listCurrenciesOptions,
  updateManualAssetValueMutation,
} from "@/api/@tanstack/react-query.gen"
import { ProblemMessages, SelectField, TextField } from "@/components/form-fields"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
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
import { formatDate, localDate } from "@/lib/dates"
import {
  manualValueChanges,
  manualValueForm,
  manualValueFormValues,
  newManualValue,
  type ManualValueFormValues,
} from "@/lib/manual-values"

// newValue asks ManualValueDialog for a value not entered yet.
export const newValue = "new"

type ManualValueDialogProps = {
  asset: Asset
  // value is the one to edit, newValue to enter one, or null when closed.
  value: ManualValue | typeof newValue | null
  onOpenChange: (open: boolean) => void
}

// ManualValueDialog enters a value of the asset by hand, or changes one. An
// asset has one value a day, so a day that has one already is refused.
export function ManualValueDialog({ asset, value, onOpenChange }: ManualValueDialogProps) {
  const editing = value !== null && value !== newValue ? value : undefined
  return (
    <Dialog open={value !== null} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {editing ? "Edit" : "Add"} a value of {asset.name}
          </DialogTitle>
          <DialogDescription>
            What one unit was worth on the day. It counts until a later value, unless you choose another
            provider.
          </DialogDescription>
        </DialogHeader>
        {value !== null && <ManualValueForm asset={asset} value={editing} onDone={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  )
}

function ManualValueForm({ asset, value, onDone }: { asset: Asset; value?: ManualValue; onDone: () => void }) {
  const queryClient = useQueryClient()
  const currencies = useQuery(listCurrenciesOptions())
  const form = useForm<ManualValueFormValues>({
    resolver: zodResolver(manualValueForm),
    defaultValues: manualValueFormValues(localDate(new Date()), value),
  })
  const onSuccess = () => {
    invalidateValues(queryClient)
    onDone()
  }
  const create = useMutation({ ...createManualAssetValueMutation(), onSuccess })
  const update = useMutation({ ...updateManualAssetValueMutation(), onSuccess })
  const saving = value ? update : create

  const currencyOptions = (currencies.data?.currencies ?? []).map((currency) => ({
    value: String(currency.id),
    label: `${currency.code} · ${currency.name}`,
  }))

  return (
    <form
      onSubmit={form.handleSubmit((values) => {
        if (!value) {
          create.mutate({ path: { id: asset.id }, body: newManualValue(values) })
          return
        }
        const body = manualValueChanges(value, values)
        if (Object.keys(body).length === 0) {
          onDone()
          return
        }
        update.mutate({ path: { id: asset.id, valueId: value.id }, body })
      })}
    >
      <FieldGroup>
        <TextField label="Day" type="date" error={form.formState.errors.date} {...form.register("date")} />
        <Controller
          control={form.control}
          name="currencyId"
          render={({ field, fieldState }) => (
            <SelectField
              id="currencyId"
              label="Currency"
              value={field.value || undefined}
              onChange={field.onChange}
              options={currencyOptions}
              placeholder="Choose…"
              error={fieldState.error}
            />
          )}
        />
        <TextField
          label="Value of one unit"
          placeholder="231.45"
          inputMode="decimal"
          autoComplete="off"
          error={form.formState.errors.value}
          {...form.register("value")}
        />
        <ProblemMessages error={saving.error} />
      </FieldGroup>
      <DialogFooter className="mt-6">
        <Button type="submit" disabled={saving.isPending}>
          {value ? "Save" : "Add value"}
        </Button>
      </DialogFooter>
    </form>
  )
}

// DeleteManualValueDialog deletes a value entered by hand, once confirmed.
export function DeleteManualValueDialog({
  asset,
  value,
  onOpenChange,
}: {
  asset: Asset
  value: ManualValue | null
  onOpenChange: (open: boolean) => void
}) {
  const queryClient = useQueryClient()
  const remove = useMutation({
    ...deleteManualAssetValueMutation(),
    onSuccess: () => {
      invalidateValues(queryClient)
      onOpenChange(false)
    },
  })

  return (
    <AlertDialog
      open={value !== null}
      onOpenChange={(open) => {
        if (!open) {
          remove.reset()
        }
        onOpenChange(open)
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Delete the value of {value && formatDate(value.date, false, undefined, "UTC")}?</AlertDialogTitle>
          <AlertDialogDescription>The value before it counts in its place.</AlertDialogDescription>
        </AlertDialogHeader>
        <ProblemMessages error={remove.error} />
        <AlertDialogFooter>
          <AlertDialogCancel>Cancel</AlertDialogCancel>
          <AlertDialogAction
            disabled={remove.isPending}
            onClick={(event) => {
              // Keep the dialog open until the gateway answers, to show why
              // it refused.
              event.preventDefault()
              if (value) {
                remove.mutate({ path: { id: asset.id, valueId: value.id } })
              }
            }}
          >
            Delete value
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

// invalidateValues refetches what a manual value feeds: the list itself, and
// the providers' answers that market values and net worth are priced with.
function invalidateValues(queryClient: ReturnType<typeof useQueryClient>) {
  for (const _id of ["listManualAssetValues", "listAssetValues"]) {
    void queryClient.invalidateQueries({ queryKey: [{ _id }] })
  }
}
