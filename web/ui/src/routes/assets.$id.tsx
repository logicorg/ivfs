import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router"
import { ArrowLeft, Pencil, Trash2 } from "lucide-react"

import type { Asset } from "@/api"
import {
  getAssetOptions,
  listCurrenciesOptions,
  listFinancialAccountsOptions,
  listHoldingsOptions,
} from "@/api/@tanstack/react-query.gen"
import { DeleteAssetDialog, EditAssetDialog } from "@/components/asset-dialogs"
import { ProblemMessages } from "@/components/form-fields"
import { useFormatAmount } from "@/components/privacy-provider"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { assetKindLabel } from "@/lib/assets"
import { formatUnits, holdingRows, type HoldingRow, type Money } from "@/lib/holdings"

export const Route = createFileRoute("/assets/$id")({
  component: AssetDetail,
})

// AssetDetail is one asset, its fields, and what each financial account holds
// of it, including holdings sold to zero, which still have a history.
function AssetDetail() {
  const id = Number(Route.useParams().id)
  const navigate = useNavigate()
  const asset = useQuery(getAssetOptions({ path: { id } }))
  const holdings = useQuery(listHoldingsOptions({ query: { assetId: id } }))
  // Closed accounts too: units can still sit in one, and its holding needs a
  // name.
  const accounts = useQuery(listFinancialAccountsOptions({ query: { includeClosed: true } }))
  const currencies = useQuery(listCurrenciesOptions())
  const [editing, setEditing] = useState<Asset | null>(null)
  const [deleting, setDeleting] = useState<Asset | null>(null)

  const queries = [asset, holdings, accounts, currencies]
  const failed = queries.find((query) => query.isError)

  return (
    <div className="flex max-w-4xl flex-col gap-6">
      <Button variant="ghost" size="sm" className="self-start" asChild>
        <Link to="/assets">
          <ArrowLeft /> Assets
        </Link>
      </Button>

      {failed ? (
        <ProblemMessages error={failed.error} />
      ) : queries.some((query) => query.isPending) || !asset.data ? (
        <p className="text-muted-foreground">Loading…</p>
      ) : (
        <>
          <div className="flex items-start gap-4">
            <div className="flex flex-col gap-1">
              <h1 className="text-2xl font-semibold">{asset.data.name}</h1>
              <AssetFacts asset={asset.data} />
            </div>
            <div className="ml-auto flex gap-2">
              <Button variant="outline" onClick={() => setEditing(asset.data)}>
                <Pencil /> Edit
              </Button>
              <Button variant="outline" onClick={() => setDeleting(asset.data)}>
                <Trash2 /> Delete
              </Button>
            </div>
          </div>
          {asset.data.description && <p>{asset.data.description}</p>}

          <h2 className="text-lg font-semibold">Holdings</h2>
          <HoldingTable
            rows={holdingRows(
              holdings.data?.holdings ?? [],
              accounts.data?.financialAccounts ?? [],
              [asset.data],
              currencies.data?.currencies ?? [],
              true,
            )}
          />
        </>
      )}

      <EditAssetDialog asset={editing} onOpenChange={(open) => !open && setEditing(null)} />
      <DeleteAssetDialog
        asset={deleting}
        onOpenChange={(open) => !open && setDeleting(null)}
        onDeleted={() => void navigate({ to: "/assets" })}
      />
    </div>
  )
}

function AssetFacts({ asset }: { asset: Asset }) {
  const facts: [string, string | undefined][] = [
    ["Ticker", asset.ticker],
    ["ISIN", asset.isin],
    ["Exchange", asset.exchange],
  ]
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-muted-foreground">
      <Badge variant="outline">{assetKindLabel(asset.kind)}</Badge>
      {facts
        .filter(([, value]) => value)
        .map(([label, value]) => (
          <span key={label}>
            {label} <span className="font-medium text-foreground">{value}</span>
          </span>
        ))}
    </div>
  )
}

function HoldingTable({ rows }: { rows: HoldingRow[] }) {
  // format shows a cost at its currency's precision, so an average cost is
  // rounded for reading; the exact one stays in the ledger.
  const formatAmount = useFormatAmount()
  const format = ({ amount, currencyCode, precision }: Money) => formatAmount(amount, currencyCode, precision)
  if (rows.length === 0) {
    return <p className="text-muted-foreground">No account holds this asset.</p>
  }
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Account</TableHead>
          <TableHead className="text-right">Units</TableHead>
          <TableHead className="text-right">Cost basis</TableHead>
          <TableHead className="text-right">Average cost</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((row) => (
          <TableRow key={row.financialAccountId}>
            <TableCell>
              <Link
                to="/holdings/$financialAccountId/$assetId"
                params={{ financialAccountId: String(row.financialAccountId), assetId: String(row.assetId) }}
                className="hover:underline"
              >
                {row.financialAccountName}
              </Link>
            </TableCell>
            <TableCell className="text-right tabular-nums">{formatUnits(row.units)}</TableCell>
            <TableCell className="text-right tabular-nums">
              <span className="flex flex-col items-end">
                {row.costBasis.map((cost) => (
                  <span key={cost.currencyCode}>{format(cost)}</span>
                ))}
                {row.unknownCostBasis && <Badge variant="outline">partly unknown</Badge>}
              </span>
            </TableCell>
            <TableCell className="text-right tabular-nums">
              {row.averageCost ? format(row.averageCost) : <span className="text-muted-foreground">—</span>}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
