import { useQuery } from "@tanstack/react-query"
import type { FieldError as FormFieldError, UseFormRegisterReturn } from "react-hook-form"

import { listCounterpartiesOptions } from "@/api/@tanstack/react-query.gen"
import { TextField } from "@/components/form-fields"
import { counterpartySuggestions, newCounterpartyName } from "@/lib/counterparty-picker"

type CounterpartyFieldProps = UseFormRegisterReturn & {
  label: string
  placeholder: string
  // value is the name the field holds, which decides whether it is new.
  value: string
  // clearing tells that an empty field removes the entry's counterparty.
  clearing?: boolean
  error?: FormFieldError
}

// CounterpartyField names who was paid, or who paid, suggesting the
// counterparties that exist. A name none has is sent as is, and the gateway
// creates it with the transaction, so naming a new one takes no extra step.
export function CounterpartyField({ label, placeholder, value, clearing, error, ...input }: CounterpartyFieldProps) {
  const counterparties = useQuery(listCounterpartiesOptions())
  const all = counterparties.data?.counterparties ?? []
  // Unknown until the list arrives, so an existing name is not called new.
  const created = counterparties.isSuccess ? newCounterpartyName(all, value) : undefined
  const listId = `${input.name}-suggestions`

  return (
    <>
      <TextField
        label={label}
        placeholder={placeholder}
        autoComplete="off"
        list={listId}
        description={
          created
            ? `New: "${created}" is added to your counterparties.`
            : clearing
              ? "Optional. Empty removes it."
              : "Optional."
        }
        error={error}
        {...input}
      />
      <datalist id={listId}>
        {counterpartySuggestions(all).map((name) => (
          <option key={name} value={name} />
        ))}
      </datalist>
    </>
  )
}
