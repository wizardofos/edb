package api_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humaecho"
	"github.com/labstack/echo/v5"

	"github.com/wizardofos/edb/backend/internal/api"
	"github.com/wizardofos/edb/backend/internal/live"
	"github.com/wizardofos/edb/backend/internal/p1"
)

func ams(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestPeriodBoundaries(t *testing.T) {
	loc := ams(t)
	at := time.Date(2026, 3, 29, 15, 0, 0, 0, loc) // DST starts this day

	day, _ := api.PeriodFor("day", at, loc)
	if got := len(day.BucketStarts()); got != 23 {
		t.Errorf("DST day has %d hours, want 23", got)
	}
	if day.Prev().Date() != "2026-03-28" || day.Next().Date() != "2026-03-30" {
		t.Errorf("prev %s next %s", day.Prev().Date(), day.Next().Date())
	}

	month, _ := api.PeriodFor("month", at, loc)
	if got := len(month.BucketStarts()); got != 31 || month.Bucket != "day" {
		t.Errorf("March has %d days", got)
	}
	if month.Prev().Date() != "2026-02-01" {
		t.Errorf("prev month %s", month.Prev().Date())
	}

	year, _ := api.PeriodFor("year", at, loc)
	starts := year.BucketStarts()
	if len(starts) != 12 || !starts[11].Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, loc)) {
		t.Errorf("year buckets %v", starts)
	}

	if _, err := api.PeriodFor("week", at, loc); err == nil {
		t.Error("week accepted")
	}
}

func TestBuildPeriodFillsAndSums(t *testing.T) {
	loc := ams(t)
	p, _ := api.PeriodFor("day", time.Date(2026, 12, 11, 12, 0, 0, 0, loc), loc)
	h := func(n int) time.Time { return p.Start.Add(time.Duration(n) * time.Hour).UTC() }

	energy := []p1.EnergyUsage{
		{PeriodStart: h(8), DeliveredKWh: 0.4, ReturnedKWh: 0.1, NetKWh: 0.3, DeliveredTariff2KWh: 0.4, ReturnedTariff2KWh: 0.1},
		{PeriodStart: h(12), DeliveredKWh: 0.2, ReturnedKWh: 1.3, NetKWh: -1.1, DeliveredTariff2KWh: 0.2, ReturnedTariff2KWh: 1.3},
		{PeriodStart: h(30)}, // outside the period: ignored
	}
	gas := []p1.GasUsage{
		{Channel: 1, PeriodStart: h(8), ConsumptionM3: 0.25},
		{Channel: 2, PeriodStart: h(8), ConsumptionM3: 0.05},
		{Channel: 1, PeriodStart: h(9), ConsumptionM3: 0.1},
	}

	b := api.BuildPeriod(p, energy, gas)
	if len(b.Buckets) != 24 || !b.HasData {
		t.Fatalf("%d buckets, has_data %v", len(b.Buckets), b.HasData)
	}
	if b.Buckets[8].GasM3 != 0.3 || !b.Buckets[9].HasData || b.Buckets[10].HasData {
		t.Errorf("gas buckets %+v %+v", b.Buckets[8], b.Buckets[9])
	}
	tot := b.Totals
	if tot.DeliveredKWh != 0.6 || tot.ReturnedKWh != 1.4 || tot.NetKWh != -0.8 || tot.GasM3 != 0.4 {
		t.Errorf("totals %+v", tot)
	}
	if b.Prev != "2026-12-10" {
		t.Errorf("prev %s", b.Prev)
	}
}

func TestPeriodEndpoint(t *testing.T) {
	up, queries := fakeP1API(t)
	client := p1.New(up.URL)
	hub := live.NewHub(client, time.Second, time.Minute, slog.New(slog.NewTextHandler(io.Discard, nil)))
	loc := ams(t)
	now := time.Date(2026, 12, 11, 14, 0, 0, 0, loc)

	e := echo.New()
	hapi := humaecho.New(e, huma.DefaultConfig("edb", "test"))
	api.Register(hapi, api.Deps{P1: client, Hub: hub, TZ: "Europe/Amsterdam", Now: func() time.Time { return now }})
	srv := httptest.NewServer(e)
	defer srv.Close()

	get := func(path string) (int, api.PeriodBody) {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var b api.PeriodBody
		_ = json.NewDecoder(resp.Body).Decode(&b)
		return resp.StatusCode, b
	}

	code, b := get("/api/period/month?date=2026-12-05")
	if code != 200 || b.Date != "2026-12-01" || len(b.Buckets) != 31 || !b.Current || b.Next != nil {
		t.Fatalf("code %d body %+v", code, b)
	}
	// The fake answers one energy day starting 2026-12-01T00:00Z, which is
	// 01:00 in Amsterdam and so matches no bucket.
	if b.HasData {
		t.Errorf("unexpected data %+v", b.Totals)
	}
	if q := (*queries)[len(*queries)-1]; q == "" {
		t.Error("no upstream query")
	}

	code, b = get("/api/period/year?date=2025-06-01")
	if code != 200 || b.Date != "2025-01-01" || b.Next == nil || *b.Next != "2026-01-01" || b.Current {
		t.Fatalf("year: code %d body %+v", code, b)
	}

	if code, _ := get("/api/period/week"); code != 422 {
		t.Errorf("week: %d", code)
	}
	if code, _ := get("/api/period/day?date=2026-13-40"); code != 422 {
		t.Errorf("bad date: %d", code)
	}
}
