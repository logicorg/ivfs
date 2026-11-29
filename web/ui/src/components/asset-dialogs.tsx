import { zodResolver } from "@hookform/resolvers/zod"
import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Controller, useForm } from "react-hook-form"
import { z } from "zod"

import type { Asset } from "@/api"
import {
  createAssetMutation,
  deleteAssetMutation,
  getAssetQueryKey,
  listAssetsQueryKey,
  updateAssetMutation,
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
import { assetChanges, assetForm, assetKindLabel } from "@/lib/assets"
import { assetKinds } from "@/lib/trade"

type DialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
}

const required = z.string().trim().min(1, "Required")

const createSchema = z.object({
  name: required,
  kind: z.string().refine((kind) => assetKinds.some((option) => option.value === kind), "Choose one"),
  ticker: z.string(),
  isin: z.string(),
  description: z.string(),
})

const editSchema = createSchema.omit({ kind: true })

// CreateAssetDialog adds an asset outside a trade. Adding one whose name
// exists finds that asset instead, unchanged, as every create does (ADR 0005).
export function CreateAssetDialog({ open, onOpenChange }: DialogProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Add an asset</DialogTitle>
          <DialogDescription>Its kind cannot change later, since value providers look the asset up by it.</DialogDescription>
        </DialogHeader>
        <CreateAssetForm onDone={() => onOpenChange(false)} />
      </DialogContent>
    </Dialog>
  )
}

function CreateAssetForm({ onDone }: { onDone: () => void }) {
  const queryClient = useQueryClient()
  const form = useForm({
    resolver: zodResolver(createSchema),
    defaultValues: { name: "", kind: "", ticker: "", isin: "", description: "" },
  })
  const create = useMutation({
    ...createAssetMutation(),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: listAssetsQueryKey() })
      onDone()
    },
  })

  return (
    <form onSubmit={form.handleSubmit((values) => create.mutate({ body: assetForm(values) }))}>
      <FieldGroup>
        <TextField label="Name" placeholder="Vanguard FTSE All-World" error={form.formState.errors.name} {...form.register("name")} />
        <Controller
          control={form.control}
          name="kind"
          render={({ field, fieldState }) => (
            <SelectField
              id="kind"
              label="Kind"
              value={field.value || undefined}
              onChange={field.onChange}
              options={assetKinds}
              placeholder="Choose…"
              error={fieldState.error}
            />
          )}
        />
        <TextField label="Ticker" placeholder="VWCE" autoComplete="off" error={form.formState.errors.ticker} {...form.register("ticker")} />
        <TextField label="ISIN" placeholder="IE00BK5BQT80" autoComplete="off" error={form.formState.errors.isin} {...form.register("isin")} />
        <TextField label="Description" error={form.formState.errors.description} {...form.register("description")} />
        <ProblemMessages error={create.error} />
      </FieldGroup>
      <DialogFooter className="mt-6">
        <Button type="submit" disabled={create.isPending}>
          Add asset
        </Button>
      </DialogFooter>
    </form>
  )
}

// EditAssetDialog changes an asset's name, ticker, ISIN, or description. The
// kind stays: value providers identify the asset by it.
export function EditAssetDialog({ asset, onOpenChange }: { asset: Asset | null } & Omit<DialogProps, "open">) {
  return (
    <Dialog open={asset !== null} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Edit {asset?.name}</DialogTitle>
          <DialogDescription>
            {asset && `${assetKindLabel(asset.kind)}. `}Empty a field to clear it. A changed ticker or ISIN changes which values providers return.
          </DialogDescription>
        </DialogHeader>
        {asset && <EditAssetForm asset={asset} onDone={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  )
}

function EditAssetForm({ asset, onDone }: { asset: Asset; onDone: () => void }) {
  const queryClient = useQueryClient()
  const form = useForm({
    resolver: zodResolver(editSchema),
    defaultValues: { name: asset.name, ticker: asset.ticker ?? "", isin: asset.isin ?? "", description: asset.description ?? "" },
  })
  const update = useMutation({
    ...updateAssetMutation(),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: listAssetsQueryKey() })
      void queryClient.invalidateQueries({ queryKey: getAssetQueryKey({ path: { id: asset.id } }) })
      onDone()
    },
  })

  return (
    <form
      onSubmit={form.handleSubmit((values) => {
        const body = assetChanges(asset, values)
        if (Object.keys(body).length === 0) {
          onDone()
          return
        }
        update.mutate({ path: { id: asset.id }, body })
      })}
    >
      <FieldGroup>
        <TextField label="Name" error={form.formState.errors.name} {...form.register("name")} />
        <TextField label="Ticker" placeholder="VWCE" autoComplete="off" error={form.formState.errors.ticker} {...form.register("ticker")} />
        <TextField label="ISIN" placeholder="IE00BK5BQT80" autoComplete="off" error={form.formState.errors.isin} {...form.register("isin")} />
        <TextField label="Description" error={form.formState.errors.description} {...form.register("description")} />
        <ProblemMessages error={update.error} />
      </FieldGroup>
      <DialogFooter className="mt-6">
        <Button type="submit" disabled={update.isPending}>
          Save
        </Button>
      </DialogFooter>
    </form>
  )
}

// DeleteAssetDialog deletes an asset, which the gateway refuses while a trade,
// a vest, or a value still refers to it.
export function DeleteAssetDialog({
  asset,
  onOpenChange,
  onDeleted,
}: { asset: Asset | null; onDeleted?: () => void } & Omit<DialogProps, "open">) {
  const queryClient = useQueryClient()
  const remove = useMutation({
    ...deleteAssetMutation(),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: listAssetsQueryKey() })
      onOpenChange(false)
      onDeleted?.()
    },
  })

  return (
    <AlertDialog
      open={asset !== null}
      onOpenChange={(open) => {
        if (!open) {
          remove.reset()
        }
        onOpenChange(open)
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Delete {asset?.name}?</AlertDialogTitle>
          <AlertDialogDescription>Only an asset with no trades, vests, or values can be deleted.</AlertDialogDescription>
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
              if (asset) {
                remove.mutate({ path: { id: asset.id } })
              }
            }}
          >
            Delete asset
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
