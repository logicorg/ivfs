package main

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/logicorg/ivfs/internal/pkg/errors"
)

const (
	xetra     = "XETR"
	frankfurt = "XFRA"
)

// mics maps an exchange, as a person may enter it (its name, a common
// abbreviation, or its MIC), to the MIC of the Deutsche Börse market it is.
var mics = map[string]string{}

func init() {
	for mic, names := range map[string][]string{
		xetra:     {"XETRA", "XETR", "ETR", "GER"},
		frankfurt: {"FRANKFURT", "FRA", "FSE", "XFRA", "BORSE FRANKFURT", "BÖRSE FRANKFURT", "FRANKFURT STOCK EXCHANGE"},
	} {
		for _, name := range names {
			mics[name] = mic
		}
	}
}

var isinPattern = regexp.MustCompile(`^[A-Z]{2}[A-Z0-9]{9}[0-9]$`)

// normalISIN returns isin as the person entered it, in the form the API
// knows it by.
func normalISIN(isin string) string {
	return strings.ToUpper(strings.TrimSpace(isin))
}

// markets returns the MICs to look an asset up on, in order, from its isin,
// exchange and kind as the person entered them. An asset this provider cannot
// price is not found rather than invalid, so that ivfs asks the next provider.
func markets(isin, exchange, kind string) ([]string, error) {
	isin = normalISIN(isin)
	if isin == "" {
		return nil, errors.ErrNotFound{ResourceType: "Instrument", ID: "none, as the asset has no ISIN"}
	}
	if !isinPattern.MatchString(isin) {
		return nil, errors.ErrInvalidParameter{Description: fmt.Sprintf(
			"the ISIN %q is not one: write two letters, nine letters or digits and a digit, such as DE0007164600", isin)}
	}
	// A bond is quoted in percent of its nominal, which is not the value of
	// one unit the spec asks for.
	if strings.EqualFold(strings.TrimSpace(kind), "bond") {
		return nil, errors.ErrNotFound{ResourceType: "Instrument", ID: isin,
			Err: errInPercent}
	}
	exchange = strings.Join(strings.Fields(strings.ToUpper(exchange)), " ")
	if exchange == "" {
		// Xetra first: it has the most turnover, so the most reliable close.
		return []string{xetra, frankfurt}, nil
	}
	mic, ok := mics[exchange]
	if !ok {
		return nil, errors.ErrNotFound{ResourceType: "Instrument", ID: isin,
			Err: fmt.Errorf("the exchange %q is not a Deutsche Börse market; this provider prices Xetra and Frankfurt", exchange)}
	}
	return []string{mic}, nil
}
