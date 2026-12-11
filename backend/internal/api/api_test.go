package api_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humaecho"
	"github.com/labstack/echo/v5"

	"github.com/wizardofos/edb/backend/internal/api"
	"github.com/wizardofos/edb/backend/internal/live"
	"github.com/wizardofos/edb/backend/internal/p1"
)

// fakeP1API mimics the p1api endpoints edb calls.
func fakeP1API(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	var queries []string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/health", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("/api/v1/readings/latest", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"id":7,"received_at":"2026-12-11T13:00:00Z","power_delivered":0.4,"power_returned":1.5,
			"energy_delivered_tariff1":100.5,"energy_delivered_tariff2":200.25,"tariff_indicator":2,
			"voltage_l1":230.1,"current_l1":6,"power_delivered_l1":0.4,"power_returned_l1":1.5,"mbus":[],"crc":1}`)
	})
	mux.HandleFunc("/api/v1/gas/latest", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `[{"channel":1,"captured_at":"2026-12-11T12:55:00Z","value_m3":1234.567,"flow_m3_per_hour":0.3}]`)
	})
	mux.HandleFunc("/api/v1/energy/usage", func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.RawQuery)
		if r.URL.Query().Get("bucket") == "minute" {
			http.Error(w, "bad bucket", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `[{"period_start":"2026-12-01T00:00:00Z","period_end":"2026-12-02T00:00:00Z","delivered_kwh":8.5,"returned_kwh":3,"net_kwh":5.5,
			"delivered_tariff1_kwh":4,"delivered_tariff2_kwh":4.5,"returned_tariff1_kwh":1,"returned_tariff2_kwh":2,"samples":86400}]`)
	})
	mux.HandleFunc("/api/v1/readings", func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.RawQuery)
		io.WriteString(w, `[{"id":1,"received_at":"2026-12-11T12:59:58Z","meter_timestamp":"2026-12-11T13:59:58+01:00","power_delivered":1.0,"power_returned":0},
			{"id":2,"received_at":"2026-12-11T12:59:59Z","meter_timestamp":"2026-12-11T13:59:59+01:00","power_delivered":0.5,"power_returned":0},
			{"id":3,"received_at":"2026-12-11T13:00:00Z","meter_timestamp":"2026-12-11T14:00:00+01:00","power_delivered":0,"power_returned":2.0}]`)
	})
	mux.HandleFunc("/api/v1/gas/usage", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `[]`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &queries
}

func newServer(t *testing.T, upstream string) *httptest.Server {
	t.Helper()
	client := p1.New(upstream)
	hub := live.NewHub(client, 20*time.Millisecond, time.Minute, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go hub.Run(ctx)

	e := echo.New()
	hapi := humaecho.New(e, huma.DefaultConfig("edb", "test"))
	api.Register(hapi, api.Deps{P1: client, Hub: hub, TZ: "Europe/Amsterdam"})
	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)
	return srv
}

func TestEnergyUsagePassesQueryAndTimeZone(t *testing.T) {
	up, queries := fakeP1API(t)
	srv := newServer(t, up.URL)

	resp, err := http.Get(srv.URL + "/api/energy/usage?bucket=month&from=2026-01-01T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var got []p1.EnergyUsage
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].NetKWh != 5.5 {
		t.Fatalf("unexpected body %+v", got)
	}
	q := (*queries)[0]
	for _, want := range []string{"bucket=month", "tz=Europe%2FAmsterdam", "from=2026-01-01T00%3A00%3A00Z"} {
		if !strings.Contains(q, want) {
			t.Errorf("upstream query %q lacks %q", q, want)
		}
	}
}

func TestUsageRejectsUnknownBucket(t *testing.T) {
	up, _ := fakeP1API(t)
	srv := newServer(t, up.URL)
	resp, err := http.Get(srv.URL + "/api/energy/usage?bucket=minute")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status %d, want 422", resp.StatusCode)
	}
}

func TestUpstreamDownIsBadGateway(t *testing.T) {
	srv := newServer(t, "http://127.0.0.1:1")
	resp, err := http.Get(srv.URL + "/api/gas/usage")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("status %d, want 502", resp.StatusCode)
	}
}

func TestLiveStreamsSnapshots(t *testing.T) {
	up, _ := fakeP1API(t)
	srv := newServer(t, up.URL)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/live", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content type %q", ct)
	}

	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var s live.Snapshot
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &s); err != nil {
			t.Fatal(err)
		}
		if !s.Connected || s.NetKW != 0.4-1.5 || s.ReturnedKW != 1.5 {
			t.Fatalf("unexpected snapshot %+v", s)
		}
		if s.DeliveredTotalKWh == nil || *s.DeliveredTotalKWh != 300.75 {
			t.Fatalf("delivered total %v", s.DeliveredTotalKWh)
		}
		if s.Gas == nil || s.Gas.ValueM3 != 1234.567 {
			t.Fatalf("gas %+v", s.Gas)
		}
		if len(s.Phases) != 1 || s.Phases[0].Name != "L1" {
			t.Fatalf("phases %+v", s.Phases)
		}
		return
	}
	t.Fatal("no snapshot received", sc.Err())
}

func TestPowerRecentDownsamples(t *testing.T) {
	up, queries := fakeP1API(t)
	srv := newServer(t, up.URL)

	resp, err := http.Get(srv.URL + "/api/power/recent?minutes=5&points=10")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var pts []api.PowerPoint
	if err := json.NewDecoder(resp.Body).Decode(&pts); err != nil {
		t.Fatal(err)
	}
	if len(pts) != 3 || pts[2].ReturnedKW != 2 || !pts[2].Time.Equal(time.Date(2026, 12, 11, 13, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected points %+v", pts)
	}
	if q := (*queries)[0]; !strings.Contains(q, "order=asc") || !strings.Contains(q, "from=") {
		t.Fatalf("upstream query %q", q)
	}
}

func TestDownsampleAverages(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	var rs []p1.Reading
	for i := range 10 {
		rs = append(rs, p1.Reading{ReceivedAt: time.Unix(int64(i), 0), PowerDelivered: f(float64(i)), PowerReturned: f(0)})
	}
	pts := api.Downsample(rs, 5)
	if len(pts) != 5 || pts[0].DeliveredKW != 0.5 || pts[4].DeliveredKW != 8.5 || !pts[4].Time.Equal(time.Unix(9, 0)) {
		t.Fatalf("unexpected %+v", pts)
	}
}
