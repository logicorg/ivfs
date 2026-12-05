// Package cashflow is the web API's cashflow endpoints.
package cashflow

import (
	"github.com/danielgtaylor/huma/v2"
	"go.temporal.io/sdk/client"
)

var tags = []string{"cashflow"}

// Register adds every cashflow endpoint to api.
func Register(api huma.API, c client.Client) {
	registerFlows(api, c)
	registerSeries(api, c)
}
