package manualvalues

import "github.com/logicorg/ivfs/web/api/gateway"

// ManualValue is what one unit of an asset was worth on a date, as entered by
// hand.
type ManualValue struct {
	ID         int64          `json:"id"`
	Date       string         `json:"date" format:"date" doc:"the UTC day the value was observed on"`
	Value      gateway.Amount `json:"value"`
	CurrencyID int64          `json:"currencyId"`
}

// ManualValueList is the asset's manual values.
type ManualValueList struct {
	Values []ManualValue `json:"values" doc:"oldest first"`
}

// ListManualValuesInput is the request of GET /api/assets/{id}/manual-values.
type ListManualValuesInput struct {
	ID int64 `path:"id" minimum:"1"`
}

// ListManualValuesOutput is the response of GET /api/assets/{id}/manual-values.
type ListManualValuesOutput struct {
	Body ManualValueList
}

// ManualValueForm is the answers to the form that enters a value.
type ManualValueForm struct {
	Date       string         `json:"date" format:"date" doc:"the day the value is for; the asset can have one value a day"`
	Value      gateway.Amount `json:"value" doc:"what one unit was worth"`
	CurrencyID int64          `json:"currencyId" minimum:"1"`
}

// CreatedManualValue is the id of the value entered, now or before.
type CreatedManualValue struct {
	ID int64 `json:"id"`
}

// CreateManualValueInput is the request of POST /api/assets/{id}/manual-values.
type CreateManualValueInput struct {
	ID   int64 `path:"id" minimum:"1"`
	Body ManualValueForm
}

// CreateManualValueOutput is the response of POST /api/assets/{id}/manual-values.
type CreateManualValueOutput struct {
	Body CreatedManualValue
}

// ManualValueChanges are the fields of a value to change; an omitted field
// stays as it is.
type ManualValueChanges struct {
	Date       *string         `json:"date,omitempty" format:"date" doc:"another day, which must have no value of its own"`
	Value      *gateway.Amount `json:"value,omitempty"`
	CurrencyID *int64          `json:"currencyId,omitempty" minimum:"1"`
}

// UpdateManualValueInput is the request of
// PATCH /api/assets/{id}/manual-values/{valueId}.
type UpdateManualValueInput struct {
	ID      int64 `path:"id" minimum:"1"`
	ValueID int64 `path:"valueId" minimum:"1"`
	Body    ManualValueChanges
}

// DeleteManualValueInput is the request of
// DELETE /api/assets/{id}/manual-values/{valueId}.
type DeleteManualValueInput struct {
	ID      int64 `path:"id" minimum:"1"`
	ValueID int64 `path:"valueId" minimum:"1"`
}
