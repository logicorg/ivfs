// formatAmount shows an exact decimal amount from the API, such as "1200.5",
// as an amount of currencyCode with precision decimal places, in the
// reader's locale unless one is given. Intl formats the decimal string
// itself, so no digit is lost to a JavaScript number. A code Intl does not
// accept as a currency, such as a four-letter token, goes after the number.
export function formatAmount(amount: string, currencyCode: string, precision?: number, locale?: string): string {
  const digits = precision === undefined ? {} : { minimumFractionDigits: precision, maximumFractionDigits: precision }
  const value = amount as Intl.StringNumericLiteral
  try {
    return new Intl.NumberFormat(locale, { style: "currency", currency: currencyCode, ...digits }).format(value)
  } catch {
    return `${new Intl.NumberFormat(locale, digits).format(value)} ${currencyCode}`
  }
}

// AmountFormat is formatAmount as a screen calls it: in the reader's locale,
// and masked while privacy mode is on.
export type AmountFormat = (amount: string, currencyCode: string, precision?: number) => string

// amountMask stands for every hidden amount, whatever its size: a mask as long
// as the number would still give away its order of magnitude.
export const amountMask = "****"

// maskAmount is what formatAmount shows in privacy mode: the mask where the
// number goes, with the currency's symbol or code where the locale puts it,
// such as "€****" or "**** €". The sign goes too, so a debt looks like a
// balance. A code Intl does not accept as a currency goes after the mask.
export function maskAmount(currencyCode: string, locale?: string): string {
  let parts: Intl.NumberFormatPart[]
  try {
    parts = new Intl.NumberFormat(locale, { style: "currency", currency: currencyCode }).formatToParts(0)
  } catch {
    return `${amountMask} ${currencyCode}`.trim()
  }
  let masked = false
  return parts
    .map(({ type, value }) => {
      if (type === "currency" || type === "literal") {
        return value
      }
      if (numberParts.has(type) && !masked) {
        masked = true
        return amountMask
      }
      return ""
    })
    .join("")
}

const numberParts = new Set<Intl.NumberFormatPartTypes>(["integer", "group", "decimal", "fraction"])

// amountFormatter is the AmountFormat for privacy mode on (hidden) or off.
export function amountFormatter(hidden: boolean, locale?: string): AmountFormat {
  if (hidden) {
    return (_amount, currencyCode) => maskAmount(currencyCode, locale)
  }
  return (amount, currencyCode, precision) => formatAmount(amount, currencyCode, precision, locale)
}
