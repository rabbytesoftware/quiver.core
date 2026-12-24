package strategies

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const homeRouter = "192.168.1.1"

var home = network{client: ownIP, gateway: homeRouter}

type surroundings struct {
	ips      []string
	found    []internetGateway
	err      error
	searches int
}

func athome(
	igds ...upnpIGD,
) *surroundings {
	s := &surroundings{ips: []string{"10.0.0.4", ownIP}}
	s.reach(homeRouter, igds...)
	return s
}

func (s *surroundings) reach(
	router string,
	igds ...upnpIGD,
) {
	s.found = nil
	for _, igd := range igds {
		s.found = append(s.found, internetGateway{upnpIGD: igd, network: network{client: ownIP, gateway: router}})
	}
}

func (s *surroundings) search(
	context.Context,
) ([]internetGateway, error) {
	s.searches++
	return s.found, s.err
}

func (s *surroundings) addresses() ([]string, error) {
	return s.ips, s.err
}

func TestGateways_AreSearchedForOnlyWhenNoneIsKnown(
	t *testing.T,
) {
	first, second := &mockUPnPIGD{}, &mockUPnPIGD{}
	testCases := []struct {
		name     string
		then     func(around *surroundings, g *gateways, known internetGateway)
		searches int
	}{
		{name: "one that is known", then: func(*surroundings, *gateways, internetGateway) {}, searches: 1},
		{name: "one that didn't answer", searches: 2, then: func(_ *surroundings, g *gateways, known internetGateway) { g.doubt(known) }},
		{name: "one from before that didn't answer", searches: 1, then: func(_ *surroundings, g *gateways, _ internetGateway) {
			g.doubt(internetGateway{upnpIGD: second, network: home})
		}},
		{name: "one found where it was that still doesn't answer", searches: 2, then: silentTwice},
		{name: "a new look at one that doesn't answer", searches: 4, then: func(around *surroundings, g *gateways, known internetGateway) {
			silentTwice(around, g, known)
			_ = g.again(context.Background())
			g.doubt(known)
		}},
		{name: "another address of this computer", searches: 2, then: func(around *surroundings, _ *gateways, _ internetGateway) {
			around.ips = []string{"172.16.0.9"}
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			around := athome(first)
			g := newGateways(around.search, around.addresses)
			known, err := g.known(t.Context(), network{})
			require.NoError(t, err)

			tc.then(around, g, known)
			_, err = g.known(t.Context(), network{})

			require.NoError(t, err)
			assert.Equal(t, tc.searches, around.searches)
		})
	}
}

func silentTwice(
	_ *surroundings,
	g *gateways,
	known internetGateway,
) {
	g.doubt(known)
	_, _ = g.known(context.Background(), network{})
	g.doubt(known)
}

func TestGateways_AReplacedOneIsFoundWhenTheOldOneIsSilent(
	t *testing.T,
) {
	old, replacement := &mockUPnPIGD{}, &mockUPnPIGD{}
	around := athome(old)
	g := newGateways(around.search, around.addresses)
	known, err := g.known(t.Context(), network{})
	require.NoError(t, err)
	around.reach("192.168.1.254", replacement)
	g.doubt(known)

	found, err := g.known(t.Context(), network{})

	require.NoError(t, err)
	assert.Equal(t, internetGateway{upnpIGD: replacement, network: network{client: ownIP, gateway: "192.168.1.254"}}, found)
}

func onTwoCards() (first, second internetGateway) {
	first = internetGateway{upnpIGD: &mockUPnPIGD{}, network: home}
	second = internetGateway{upnpIGD: &mockUPnPIGD{}, network: network{client: "10.0.0.4", gateway: "10.0.0.1"}}
	return first, second
}

func TestGateways_OfSeveralTheOneThatIsAsked(
	t *testing.T,
) {
	first, second := onTwoCards()
	testCases := []struct {
		name   string
		then   func(around *surroundings, g *gateways)
		madeAt network
		want   internetGateway
	}{
		{name: "the first at the beginning", then: func(*surroundings, *gateways) {}, want: first},
		{name: "the one the mapping was made at", then: func(*surroundings, *gateways) {}, madeAt: second.network, want: second},
		{name: "the one from before, though another answers first now", then: lookedForAgain(second, first), want: first},
		{name: "the one the mapping was made at, though another was kept", then: lookedForAgain(second, first), madeAt: second.network, want: second},
		{name: "another when the one from before is found but was silent", then: silentThenLater(first, second), want: second},
		{name: "the silent one when the mapping was made at it", then: silentThenLater(first, second), madeAt: first.network, want: first},
		{name: "the silent one when no other is found", then: silentThenLater(first), want: first},
		{name: "another when the one from before is gone", then: silentThenLater(second), want: second},
		{name: "another when the one the mapping was made at is gone", then: silentThenLater(second), madeAt: first.network, want: second},
		{name: "whichever answers first when the one from before refused to open", want: second, then: func(around *surroundings, g *gateways) {
			g.letGo(first)
			lookedForAgain(second, first)(around, g)
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			around := athome()
			around.found = []internetGateway{first, second}
			g := newGateways(around.search, around.addresses)
			_, err := g.known(t.Context(), network{})
			require.NoError(t, err)

			tc.then(around, g)
			asked, err := g.known(t.Context(), tc.madeAt)

			require.NoError(t, err)
			assert.Equal(t, tc.want.network, asked.network)
		})
	}
}

func lookedForAgain(
	found ...internetGateway,
) func(around *surroundings, g *gateways) {
	return func(around *surroundings, g *gateways) {
		around.found = found
		_ = g.again(context.Background())
	}
}

func silentThenLater(
	found ...internetGateway,
) func(around *surroundings, g *gateways) {
	return func(around *surroundings, g *gateways) {
		g.doubt(around.found[0])
		around.found = found
	}
}

type slowSearch struct {
	*surroundings
	answer chan struct{}
}

func (s slowSearch) search(
	ctx context.Context,
) ([]internetGateway, error) {
	<-s.answer
	return s.surroundings.search(ctx)
}

func TestGateways_WhoeverComesMeanwhileWaitsForTheSearch(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		around *surroundings
		want   error
	}{
		{name: "that finds one", around: athome(&mockUPnPIGD{})},
		{name: "that finds none", around: athome(), want: ErrNoIGD},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			first, second := askedAtOnce(t, tc.around)

			require.ErrorIs(t, first, tc.want)
			require.ErrorIs(t, second, tc.want)
			assert.Equal(t, 1, tc.around.searches)
		})
	}
}

func askedAtOnce(
	t *testing.T,
	around *surroundings,
) (first, second error) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		slow := slowSearch{surroundings: around, answer: make(chan struct{})}
		g, answered := newGateways(slow.search, around.addresses), make(chan error, 2)
		ask := func() {
			_, err := g.known(t.Context(), network{})
			answered <- err
		}
		go ask()
		go ask()
		synctest.Wait()
		close(slow.answer)
		first, second = <-answered, <-answered
	})
	return first, second
}

func TestGateways_ASearchThatWasCutShortIsNoAnswerForOthers(
	t *testing.T,
) {
	asking, giveUp := context.WithCancel(t.Context())
	g := newGateways(func(context.Context) ([]internetGateway, error) {
		giveUp()
		return nil, nil
	}, athome().addresses)
	require.ErrorIs(t, g.again(asking), ErrNoIGD)

	searches, failure := g.lastSearch()

	assert.Zero(t, searches)
	assert.NoError(t, failure)
}

func TestGateways_ASilentOneIsDoubtedOnce(
	t *testing.T,
) {
	around := athome(&mockUPnPIGD{})
	g := newGateways(around.search, around.addresses)
	known, err := g.known(t.Context(), network{})
	require.NoError(t, err)

	g.doubt(known)
	g.doubt(known)

	assert.Equal(t, []network{home}, g.doubted)
}

func TestGateways_OneThatDoesNotSayWhichAddressItSees(
	t *testing.T,
) {
	igd := &mockUPnPIGD{}
	around := &surroundings{ips: []string{ownIP}, found: []internetGateway{{upnpIGD: igd, network: network{client: "<nil>", gateway: homeRouter}}}}

	found, err := newGateways(around.search, around.addresses).known(t.Context(), network{})

	require.NoError(t, err)
	assert.Equal(t, internetGateway{upnpIGD: igd, network: home}, found)
}

func TestGateways_NoneToBeHad(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		around *surroundings
		want   error
	}{
		{name: "nothing answers", around: athome(), want: ErrNoIGD},
		{name: "no network", around: &surroundings{err: errNetwork}, want: errNetwork},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGateways(tc.around.search, tc.around.addresses)

			_, known := g.known(t.Context(), network{})
			again := g.again(t.Context())

			require.ErrorIs(t, known, tc.want)
			require.ErrorIs(t, again, tc.want)
		})
	}
}
