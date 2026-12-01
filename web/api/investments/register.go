// Package investments is the web API's investment endpoints: a buy, a sale, a
// vest or a transfer in to a brokerage account, each recorded as one position
// movement and, but for a transfer in of unknown cost, one journal entry
// (ADR 0009).
package investments

import (
	"github.com/danielgtaylor/huma/v2"
	"go.temporal.io/sdk/client"
)

var tags = []string{"investments"}

// Register adds every investment endpoint to api.
func Register(api huma.API, c client.Client) {
	registerBuy(api, c)
	registerSell(api, c)
	registerVest(api, c)
	registerTransferIn(api, c)
}
