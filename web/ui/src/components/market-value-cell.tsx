import type { UseQueryResult } from "@tanstack/react-query"

import type { AssetValues, Currency, ErrorModel } from "@/api"
import { useFormatAmount } from "@/components/privacy-provider"
import { Badge } from "@/components/ui/badge"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { marketValue } from "@/lib/asset-values"
import { formatDate } from "@/lib/dates"
import type { Money } from "@/lib/holdings"
import { problemMessages } from "@/lib/problem"

// MarketValueCell shows what units are worth today by the chosen provider,
// a holding's units or one for an asset's price, with a pick of the providers
// that have a value and why the others do not.
export function MarketValueCell({
  units,
  values,
  chosen,
  onChoose,
  currencies,
}: {
  units: string
  values?: UseQueryResult<AssetValues, ErrorModel>
  chosen?: string
  onChoose: (provider: string) => void
  currencies: Currency[]
}) {
  // format shows a cost at its currency's precision, so an average cost is
  // rounded for reading; the exact one stays in the ledger.
  const formatAmount = useFormatAmount()
  const format = ({ amount, currencyCode, precision }: Money) => formatAmount(amount, currencyCode, precision)
  if (!values || values.isPending) {
    return <span className="text-muted-foreground">…</span>
  }
  if (values.isError) {
    return (
      <Tooltip>
        <TooltipTrigger className="text-muted-foreground">unavailable</TooltipTrigger>
        <TooltipContent>{problemMessages(values.error).join(" ")}</TooltipContent>
      </Tooltip>
    )
  }
  const worth = marketValue(units, values.data, chosen, currencies)
  const errors = values.data.errors
  return (
    <span className="flex flex-col items-end gap-1">
      {worth ? (
        <span title={`${format(worth.price)} a unit, observed ${formatDate(worth.observedAt, true)}`}>
          {format(worth.value)}
        </span>
      ) : (
        <span className="text-muted-foreground">—</span>
      )}
      <span className="flex items-center gap-1">
        {errors.length > 0 && (
          <Tooltip>
            <TooltipTrigger>
              <Badge variant="outline">{errors.length} unavailable</Badge>
            </TooltipTrigger>
            <TooltipContent>
              {errors.map((error) => (
                <p key={error.provider}>
                  {error.provider}: {error.detail}
                </p>
              ))}
            </TooltipContent>
          </Tooltip>
        )}
        {worth && worth.providers.length > 1 ? (
          <Select value={worth.provider} onValueChange={onChoose}>
            <SelectTrigger size="sm" aria-label="Value provider">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {worth.providers.map((provider) => (
                <SelectItem key={provider} value={provider}>
                  {provider}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        ) : (
          worth && <span className="text-xs text-muted-foreground">{worth.provider}</span>
        )}
      </span>
    </span>
  )
}
