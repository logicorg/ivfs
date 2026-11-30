import { useEffect, useState } from "react"
import { useQueries, useQuery } from "@tanstack/react-query"
import { createFileRoute, Link } from "@tanstack/react-router"
import { Pencil, Plus, Trash2 } from "lucide-react"

import type { Asset, Currency } from "@/api"
import { listAssetsOptions, listAssetValuesOptions, listCurrenciesOptions, listHoldingsOptions } from "@/api/@tanstack/react-query.gen"
import { CreateAssetDialog, DeleteAssetDialog, EditAssetDialog } from "@/components/asset-dialogs"
import { ProblemMessages } from "@/components/form-fields"
import { MarketValueCell } from "@/components/market-value-cell"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { useProviderChoices, type Choices } from "@/hooks/use-provider-choices"
import { assetKindLabel, unitsByAsset } from "@/lib/assets"
import { localDate } from "@/lib/dates"
import { formatUnits } from "@/lib/holdings"

// AssetsSearch is the screen's filter, kept in the URL.
type AssetsSearch = { name?: string; ticker?: string }

export const Route = createFileRoute("/assets/")({
  validateSearch: (search: Record<string, unknown>): AssetsSearch => ({
    name: typeof search.name === "string" && search.name !== "" ? search.name : undefined,
    ticker: typeof search.ticker === "string" && search.ticker !== "" ? search.ticker : undefined,
  }),
  component: Assets,
})

function Assets() {
  const { name, ticker } = Route.useSearch()
  const filtered = name !== undefined || ticker !== undefined
  const assets = useQuery(listAssetsOptions({ query: { nameContains: name, tickerContains: ticker } }))
  const holdings = useQuery(listHoldingsOptions())
  const currencies = useQuery(listCurrenciesOptions())
  const choices = useProviderChoices()
  const [creating, setCreating] = useState(false)
  const [editing, setEditing] = useState<Asset | null>(null)
  const [deleting, setDeleting] = useState<Asset | null>(null)

  const queries = [assets, holdings, currencies]
  const failed = queries.find((query) => query.isError)

  return (
    <div className="flex max-w-5xl flex-col gap-6">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-semibold">Assets</h1>
        <Button onClick={() => setCreating(true)}>
          <Plus />
          Add asset
        </Button>
      </div>

      <div className="flex gap-2">
        <FilterInput field="name" label="Name contains" value={name} className="max-w-xs" />
        <FilterInput field="ticker" label="Ticker contains" value={ticker} className="max-w-40" />
      </div>

      {failed ? (
        <ProblemMessages error={failed.error} />
      ) : queries.some((query) => query.isPending) ? (
        <p className="text-muted-foreground">Loading…</p>
      ) : assets.data?.assets.length === 0 ? (
        <p className="text-muted-foreground">{filtered ? "No asset matches." : "No assets yet."}</p>
      ) : (
        <AssetTable
          assets={assets.data?.assets ?? []}
          units={unitsByAsset(holdings.data?.holdings ?? [])}
          currencies={currencies.data?.currencies ?? []}
          choices={choices}
          onEdit={setEditing}
          onDelete={setDeleting}
        />
      )}

      <CreateAssetDialog open={creating} onOpenChange={setCreating} />
      <EditAssetDialog asset={editing} onOpenChange={(open) => !open && setEditing(null)} />
      <DeleteAssetDialog asset={deleting} onOpenChange={(open) => !open && setDeleting(null)} />
    </div>
  )
}

// filterDelay is how long typing pauses before a filter applies, so a word
// typed is one request rather than one per letter.
const filterDelay = 300

// FilterInput holds what is typed and puts it in the URL once typing pauses.
function FilterInput({
  field,
  label,
  value,
  className,
}: {
  field: keyof AssetsSearch
  label: string
  value: string | undefined
  className?: string
}) {
  const navigate = Route.useNavigate()
  const [text, setText] = useState(value ?? "")
  useEffect(() => {
    if (text === (value ?? "")) {
      return
    }
    const timer = setTimeout(
      () => void navigate({ search: (prev) => ({ ...prev, [field]: text || undefined }), replace: true }),
      filterDelay,
    )
    return () => clearTimeout(timer)
  }, [text, value, field, navigate])

  return (
    <Input
      aria-label={label}
      placeholder={`${label}…`}
      value={text}
      onChange={(event) => setText(event.target.value)}
      className={className}
    />
  )
}

function AssetTable({
  assets,
  units,
  currencies,
  choices,
  onEdit,
  onDelete,
}: {
  assets: Asset[]
  units: Map<number, string>
  currencies: Currency[]
  choices: Choices
  onEdit: (asset: Asset) => void
  onDelete: (asset: Asset) => void
}) {
  const byName = [...assets].sort((a, b) => a.name.localeCompare(b.name))
  const today = localDate(new Date())
  const values = useQueries({
    queries: byName.map((asset) => listAssetValuesOptions({ path: { id: asset.id }, query: { from: today, to: today } })),
  })

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Name</TableHead>
          <TableHead>Kind</TableHead>
          <TableHead>Ticker</TableHead>
          <TableHead>ISIN</TableHead>
          <TableHead className="text-right">Price today</TableHead>
          <TableHead className="text-right">Units held</TableHead>
          <TableHead className="w-24" />
        </TableRow>
      </TableHeader>
      <TableBody>
        {byName.map((asset, i) => (
          <TableRow key={asset.id}>
            <TableCell className="font-medium">
              <Link to="/assets/$id" params={{ id: String(asset.id) }} className="hover:underline">
                {asset.name}
              </Link>
            </TableCell>
            <TableCell>{assetKindLabel(asset.kind)}</TableCell>
            <TableCell>{asset.ticker}</TableCell>
            <TableCell className="font-mono text-xs">{asset.isin}</TableCell>
            <TableCell className="text-right tabular-nums">
              <MarketValueCell
                units="1"
                values={values[i]}
                chosen={choices.chosen[asset.id]}
                onChoose={(provider) => choices.choose(asset.id, provider)}
                currencies={currencies}
              />
            </TableCell>
            <TableCell className="text-right tabular-nums">{formatUnits(units.get(asset.id) ?? "0")}</TableCell>
            <TableCell>
              <Button variant="ghost" size="icon" aria-label={`Edit ${asset.name}`} onClick={() => onEdit(asset)}>
                <Pencil />
              </Button>
              <Button variant="ghost" size="icon" aria-label={`Delete ${asset.name}`} onClick={() => onDelete(asset)}>
                <Trash2 />
              </Button>
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
