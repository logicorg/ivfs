// Package manualvalues is the web API's endpoints over the values of an asset
// entered by hand: the ones the manual provider answers with.
package manualvalues

import (
	"time"

	"github.com/danielgtaylor/huma/v2"
	"go.temporal.io/sdk/client"
)

var tags = []string{"assets"}

// Register adds every endpoint of an asset's manual values to api.
func Register(api huma.API, c client.Client) {
	registerList(api, c)
	registerCreate(api, c)
	registerUpdate(api, c)
	registerDelete(api, c)
}

// parseDate is the start of date's UTC day, the instant a value entered for
// the day is stored at: the value of a day is the latest observed before it
// ends, so it counts for the whole day.
func parseDate(date string) (time.Time, error) {
	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return time.Time{}, huma.Error422UnprocessableEntity("date is not a date, such as 2026-12-01")
	}
	return day, nil
}
