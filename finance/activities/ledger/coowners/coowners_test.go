package coowners

import (
	"testing"

	cot "github.com/logicorg/ivfs/finance/common/types/coownertypes"
	"github.com/logicorg/ivfs/internal/pkg/temporaltesting"
	"github.com/logicorg/ivfs/internal/pkg/tenancy"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/sqllib"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

type UnitTestSuite struct {
	temporaltesting.TemporalDBUnitTestSuite
	aa *Activities
}

func (s *UnitTestSuite) SetupTest() {
	s.SetupTestEnvironment()
	s.aa = &Activities{Pools: tenancy.Static(s.DB)}
	s.Env.RegisterActivity(s.aa)
}
func (s *UnitTestSuite) BeforeTest(_, _ string) { sqllib.InitDatabaseT(s.T(), s.DB) }
func (s *UnitTestSuite) AfterTest(_, _ string)  { s.DropAllTables() }
func Test_UnitTestSuite(t *testing.T)           { suite.Run(t, new(UnitTestSuite)) }

// share is a co-owner by counterparty name, so that a table can name one
// before its fixtures exist. A name with no fixture is a counterparty that
// does not exist.
type share struct {
	who   string
	ratio string
}

// coOwnersOf turns shares into the input of an activity.
func coOwnersOf(s *UnitTestSuite, counterparties map[string]int64, shares []share) []cot.CoOwner {
	s.T().Helper()

	coOwners := make([]cot.CoOwner, len(shares))
	for i, sh := range shares {
		id, ok := counterparties[sh.who]
		if !ok {
			id = 999999
		}
		coOwners[i] = cot.CoOwner{CounterpartyID: id, Share: decimal.RequireFromString(sh.ratio)}
	}
	return coOwners
}

// sharesOf turns co-owners back into shares, which also checks that each
// came with its counterparty.
func sharesOf(s *UnitTestSuite, coOwners []model.FinancialAccountCoOwner) []share {
	s.T().Helper()

	shares := make([]share, len(coOwners))
	for i, coOwner := range coOwners {
		require.NotNil(s.T(), coOwner.Counterparty)
		shares[i] = share{who: coOwner.Counterparty.Name, ratio: coOwner.Share.String()}
	}
	return shares
}
