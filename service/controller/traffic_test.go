package controller

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/XMPlusDev/XMPlus/api"
	"github.com/XMPlusDev/XMPlus/app/xdispatcher"
	"github.com/XMPlusDev/XMPlus/utility/limiter"
	"github.com/XMPlusDev/XMPlus/utility/rule"
	xstats "github.com/xmplusdev/xray-core/v25/app/stats"
	"github.com/xmplusdev/xray-core/v25/features/stats"
)

type trafficPanel struct {
	api.API
	reports  [][]api.SubscriptionTraffic
	onReport func() error
}

func (p *trafficPanel) ReportSubscriptionTraffic(batch *[]api.SubscriptionTraffic) error {
	p.reports = append(p.reports, append([]api.SubscriptionTraffic(nil), (*batch)...))
	if p.onReport != nil {
		f := p.onReport
		p.onReport = nil
		return f()
	}
	return nil
}

func trafficFixture(t *testing.T) (*Controller, *trafficPanel, [2][2]stats.Counter) {
	t.Helper()
	manager, err := xstats.NewManager(context.Background(), &xstats.Config{})
	if err != nil {
		t.Fatal(err)
	}
	panel := new(trafficPanel)
	users := []api.SubscriptionInfo{{UID: 1, Email: "one@example.test"}, {UID: 2, Email: "two@example.test"}}
	c := &Controller{Tag: "test", subscriptionList: &users, apiClient: panel, stm: manager,
		dispatcher: &xdispatcher.DefaultDispatcher{Limiter: limiter.New(), RuleManager: rule.New()}}
	if err := c.AddInboundLimiter(c.Tag, 0, &users, nil); err != nil {
		t.Fatal(err)
	}
	var counters [2][2]stats.Counter
	for i, user := range users {
		for j, direction := range []string{"uplink", "downlink"} {
			name := "user>>>" + c.buildUserTag(&user) + ">>>traffic>>>" + direction
			counters[i][j], err = manager.RegisterCounter(name)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	return c, panel, counters
}

func collectTraffic(t *testing.T, c *Controller) {
	t.Helper()
	if err := c.userInfoMonitor(); err != nil {
		t.Fatal(err)
	}
}

func TestTrafficInFlight(t *testing.T) {
	c, panel, counters := trafficFixture(t)
	up, down := counters[0][0], counters[0][1]
	up.Add(2778331)
	down.Add(80144775)
	panel.onReport = func() error {
		// Bytes that arrived while the first request was waiting for the panel.
		up.Add(492180)
		return nil
	}
	collectTraffic(t, c)
	up.Add(16564673)
	down.Add(18420)
	collectTraffic(t, c)
	collectTraffic(t, c) // idle interval must not charge again
	want := [][]api.SubscriptionTraffic{
		{{UID: 1, Email: "one@example.test", Upload: 2778331, Download: 80144775}},
		{{UID: 1, Email: "one@example.test", Upload: 17056853, Download: 18420}},
	}
	if !reflect.DeepEqual(panel.reports, want) {
		t.Fatalf("reports = %+v, want %+v", panel.reports, want)
	}
}

func TestTrafficFailedReport(t *testing.T) {
	c, panel, counters := trafficFixture(t)
	counters[0][0].Add(100)
	counters[0][1].Add(300)
	counters[1][1].Add(50)
	panel.onReport = func() error {
		counters[0][0].Add(9)
		counters[0][1].Add(8)
		counters[1][0].Add(23)
		return errors.New("panel unavailable")
	}
	collectTraffic(t, c)
	collectTraffic(t, c)
	collectTraffic(t, c)
	want := [][]api.SubscriptionTraffic{
		{{UID: 1, Email: "one@example.test", Upload: 100, Download: 300}, {UID: 2, Email: "two@example.test", Download: 50}},
		{{UID: 1, Email: "one@example.test", Upload: 109, Download: 308}, {UID: 2, Email: "two@example.test", Upload: 23, Download: 50}},
	}
	if !reflect.DeepEqual(panel.reports, want) {
		t.Fatalf("reports = %+v, want %+v", panel.reports, want)
	}
}

func TestTrafficIndependentCounters(t *testing.T) {
	c, panel, counters := trafficFixture(t)
	collectTraffic(t, c)
	counters[0][0].Add(120)
	counters[1][1].Add(35)
	panel.onReport = func() error {
		counters[0][0].Add(19)
		counters[0][1].Add(47)
		counters[1][1].Add(22)
		return nil
	}
	collectTraffic(t, c)
	collectTraffic(t, c)
	collectTraffic(t, c)
	want := [][]api.SubscriptionTraffic{
		{{UID: 1, Email: "one@example.test", Upload: 120}, {UID: 2, Email: "two@example.test", Download: 35}},
		{{UID: 1, Email: "one@example.test", Upload: 19, Download: 47}, {UID: 2, Email: "two@example.test", Download: 22}},
	}
	if !reflect.DeepEqual(panel.reports, want) {
		t.Fatalf("reports = %+v, want %+v", panel.reports, want)
	}
}
