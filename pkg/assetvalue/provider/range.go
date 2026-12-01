// Package provider is what the asset value providers in providers/ share to
// answer docs/specs/asset-value-provider.v1.yaml over HTTP (ADR 0014): the
// range a request asks for, and answers and problems written as the spec
// says.
package provider

import (
	"fmt"
	"net/url"
	"time"

	ierrors "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/assetvalue"
)

// ParseRange reads the range the spec asks for from query.
func ParseRange(query url.Values) (assetvalue.Range, error) {
	var missing []string
	for _, name := range []string{"from", "to"} {
		if query.Get(name) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return assetvalue.Range{}, ierrors.ErrMissingRequiredParameter{Parameters: missing}
	}
	r := assetvalue.Range{Interval: assetvalue.Interval(query.Get("interval"))}
	for _, bound := range []struct {
		name string
		date *time.Time
	}{{"from", &r.From}, {"to", &r.To}} {
		date, err := time.Parse(time.DateOnly, query.Get(bound.name))
		if err != nil {
			return assetvalue.Range{}, ierrors.ErrInvalidParameter{Description: fmt.Sprintf(
				"%s is %q, not a date, such as 2026-10-10", bound.name, query.Get(bound.name))}
		}
		*bound.date = date
	}
	if _, err := r.Dates(); err != nil {
		return assetvalue.Range{}, err
	}
	return r, nil
}
