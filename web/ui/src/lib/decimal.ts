// addDecimals adds two decimal strings, such as "1200.5" and "-0.25",
// exactly: both are scaled to whole numbers as BigInts, so no digit is lost
// to a JavaScript number.
export function addDecimals(a: string, b: string): string {
  const scale = Math.max(fractionDigits(a), fractionDigits(b))
  const sum = toScaled(a, scale) + toScaled(b, scale)
  return fromScaled(sum, scale)
}

// multiplyDecimals multiplies two decimal strings, such as units by a price,
// exactly, keeping every digit of the product.
export function multiplyDecimals(a: string, b: string): string {
  const scaleA = fractionDigits(a)
  const scaleB = fractionDigits(b)
  return fromScaled(toScaled(a, scaleA) * toScaled(b, scaleB), scaleA + scaleB)
}

// divideDecimals divides a by b exactly, rounded half away from zero to
// places fraction digits. It throws when b is zero.
export function divideDecimals(a: string, b: string, places: number): string {
  const scaleA = fractionDigits(a)
  const scaleB = fractionDigits(b)
  const divisor = toScaled(b, scaleB) * 10n ** BigInt(scaleA)
  if (divisor === 0n) {
    throw new RangeError(`cannot divide ${a} by zero`)
  }
  const dividend = toScaled(a, scaleA) * 10n ** BigInt(scaleB + places)
  let quotient = dividend / divisor
  const remainder = dividend % divisor
  const abs = (n: bigint) => (n < 0n ? -n : n)
  if (2n * abs(remainder) >= abs(divisor)) {
    quotient += (dividend < 0n) === (divisor < 0n) ? 1n : -1n
  }
  return fromScaled(quotient, places)
}

// negate is amount with its sign flipped.
export function negate(amount: string): string {
  if (amount === "0") {
    return amount
  }
  return amount.startsWith("-") ? amount.slice(1) : `-${amount}`
}

function fractionDigits(amount: string): number {
  const point = amount.indexOf(".")
  return point === -1 ? 0 : amount.length - point - 1
}

function toScaled(amount: string, scale: number): bigint {
  const [whole, fraction = ""] = amount.split(".")
  const sign = whole.startsWith("-") ? -1n : 1n
  const digits = whole.replace(/^[-+]/, "") + fraction.padEnd(scale, "0")
  return sign * BigInt(digits)
}

function fromScaled(value: bigint, scale: number): string {
  const sign = value < 0n ? "-" : ""
  const digits = (value < 0n ? -value : value).toString().padStart(scale + 1, "0")
  if (scale === 0) {
    return sign + digits
  }
  const fraction = digits.slice(-scale).replace(/0+$/, "")
  const whole = digits.slice(0, -scale)
  return sign + whole + (fraction ? `.${fraction}` : "")
}

// percentOf is part as a percentage of whole, such as "36.67" for 1100 of
// 3000, rounded to places fraction digits, or undefined when whole is zero,
// so a rate can be told apart from an undefined one.
export function percentOf(part: string, whole: string, places: number): string | undefined {
  if (compareDecimals(whole, "0") === 0) {
    return undefined
  }
  return multiplyDecimals(divideDecimals(part, whole, places + 2), "100")
}

// compareDecimals orders two decimal strings by value, exactly: negative when
// a is less than b, positive when it is more, and zero when they are equal.
export function compareDecimals(a: string, b: string): number {
  const difference = addDecimals(a, negate(b))
  return difference === "0" ? 0 : difference.startsWith("-") ? -1 : 1
}
