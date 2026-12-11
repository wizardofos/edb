// Package api registers edb's REST and streaming endpoints under /api.
package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/sse"

	"github.com/wizardofos/edb/backend/internal/live"
	"github.com/wizardofos/edb/backend/internal/p1"
)

// Upstream is the part of the p1api client the handlers need.
type Upstream interface {
	Health(ctx context.Context) error
	EnergyUsage(ctx context.Context, q p1.UsageQuery) ([]p1.EnergyUsage, error)
	GasUsage(ctx context.Context, q p1.UsageQuery) ([]p1.GasUsage, error)
	Readings(ctx context.Context, from, to time.Time, limit int) ([]p1.Reading, error)
}

// Deps are what the handlers work with.
type Deps struct {
	P1        Upstream
	Hub       *live.Hub
	TZ        string
	Keepalive time.Duration
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Register adds every endpoint to api.
func Register(api huma.API, d Deps) {
	if d.Keepalive <= 0 {
		d.Keepalive = 15 * time.Second
	}

	huma.Register(api, huma.Operation{
		OperationID: "health",
		Method:      http.MethodGet,
		Path:        "/api/health",
		Summary:     "Health of edb and of the p1api it reads from",
		Tags:        []string{"System"},
	}, func(ctx context.Context, _ *struct{}) (*HealthOutput, error) {
		out := &HealthOutput{}
		out.Body.Status = "ok"
		out.Body.P1API = "ok"
		if err := d.P1.Health(ctx); err != nil {
			out.Body.P1API = "unavailable"
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "energy-usage",
		Method:      http.MethodGet,
		Path:        "/api/energy/usage",
		Summary:     "Electricity used and returned per period",
		Tags:        []string{"Usage"},
	}, func(ctx context.Context, in *UsageInput) (*EnergyUsageOutput, error) {
		u, err := d.P1.EnergyUsage(ctx, in.query(d.TZ))
		if err != nil {
			return nil, upstreamError(err)
		}
		if u == nil {
			u = []p1.EnergyUsage{}
		}
		return &EnergyUsageOutput{Body: u}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "gas-usage",
		Method:      http.MethodGet,
		Path:        "/api/gas/usage",
		Summary:     "Gas used per period",
		Tags:        []string{"Usage"},
	}, func(ctx context.Context, in *UsageInput) (*GasUsageOutput, error) {
		u, err := d.P1.GasUsage(ctx, in.query(d.TZ))
		if err != nil {
			return nil, upstreamError(err)
		}
		if u == nil {
			u = []p1.GasUsage{}
		}
		return &GasUsageOutput{Body: u}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "power-recent",
		Method:      http.MethodGet,
		Path:        "/api/power/recent",
		Summary:     "Power to and from the grid over the last minutes, to seed the live chart",
		Tags:        []string{"Live"},
	}, func(ctx context.Context, in *RecentInput) (*RecentOutput, error) {
		to := time.Now()
		from := to.Add(-time.Duration(in.Minutes) * time.Minute)
		rs, err := d.P1.Readings(ctx, from, to, 10000)
		if err != nil && !errors.Is(err, p1.ErrNotFound) {
			return nil, upstreamError(err)
		}
		return &RecentOutput{Body: Downsample(rs, in.Points)}, nil
	})

	registerPeriod(api, d)

	sse.Register(api, huma.Operation{
		OperationID: "live",
		Method:      http.MethodGet,
		Path:        "/api/live",
		Summary:     "Live power and gas, about once a second (Server-Sent Events)",
		Tags:        []string{"Live"},
	}, map[string]any{
		"snapshot": live.Snapshot{},
	}, func(ctx context.Context, _ *struct{}, send sse.Sender) {
		ch, stop := d.Hub.Subscribe()
		defer stop()
		keep := time.NewTicker(d.Keepalive)
		defer keep.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case s := <-ch:
				if err := send.Data(s); err != nil {
					return
				}
			case <-keep.C:
				if err := send.Comment("keepalive"); err != nil {
					return
				}
			}
		}
	})
}

// HealthOutput is the body of /api/health.
type HealthOutput struct {
	Body struct {
		Status string `json:"status" example:"ok"`
		P1API  string `json:"p1api" enum:"ok,unavailable"`
	}
}

// UsageInput selects the periods to return.
type UsageInput struct {
	Bucket string    `query:"bucket" enum:"hour,day,week,month,year" default:"day"`
	From   time.Time `query:"from" doc:"Start, RFC 3339 (exclusive)"`
	To     time.Time `query:"to" doc:"End, RFC 3339 (inclusive)"`
	Limit  int       `query:"limit" minimum:"1" maximum:"10000" default:"400"`
	Order  string    `query:"order" enum:"asc,desc" default:"asc"`
}

func (in *UsageInput) query(tz string) p1.UsageQuery {
	q := p1.UsageQuery{Bucket: in.Bucket, TZ: tz, Limit: in.Limit, Order: in.Order}
	if !in.From.IsZero() {
		q.From = &in.From
	}
	if !in.To.IsZero() {
		q.To = &in.To
	}
	return q
}

// RecentInput selects the window of /api/power/recent.
type RecentInput struct {
	Minutes int `query:"minutes" minimum:"1" maximum:"120" default:"10"`
	Points  int `query:"points" minimum:"10" maximum:"2000" default:"600"`
}

// PowerPoint is one point of the live chart.
type PowerPoint struct {
	Time        time.Time `json:"time"`
	DeliveredKW float64   `json:"delivered_kw"`
	ReturnedKW  float64   `json:"returned_kw"`
}

// RecentOutput is the body of /api/power/recent.
type RecentOutput struct {
	Body []PowerPoint
}

// Downsample turns readings into at most n points, averaging neighbours.
func Downsample(rs []p1.Reading, n int) []PowerPoint {
	pts := make([]PowerPoint, 0, len(rs))
	for _, r := range rs {
		if r.PowerDelivered == nil && r.PowerReturned == nil {
			continue
		}
		t := r.ReceivedAt
		if r.MeterTimestamp != nil {
			t = *r.MeterTimestamp
		}
		p := PowerPoint{Time: t.UTC()}
		if r.PowerDelivered != nil {
			p.DeliveredKW = *r.PowerDelivered
		}
		if r.PowerReturned != nil {
			p.ReturnedKW = *r.PowerReturned
		}
		pts = append(pts, p)
	}
	if n <= 0 || len(pts) <= n {
		return pts
	}
	out := make([]PowerPoint, 0, n)
	size := float64(len(pts)) / float64(n)
	for i := range n {
		lo, hi := int(float64(i)*size), int(float64(i+1)*size)
		if hi <= lo {
			continue
		}
		var a PowerPoint
		for _, p := range pts[lo:hi] {
			a.DeliveredKW += p.DeliveredKW
			a.ReturnedKW += p.ReturnedKW
		}
		k := float64(hi - lo)
		a.DeliveredKW /= k
		a.ReturnedKW /= k
		a.Time = pts[hi-1].Time
		out = append(out, a)
	}
	return out
}

// EnergyUsageOutput is the body of /api/energy/usage.
type EnergyUsageOutput struct {
	Body []p1.EnergyUsage
}

// GasUsageOutput is the body of /api/gas/usage.
type GasUsageOutput struct {
	Body []p1.GasUsage
}

func upstreamError(err error) error {
	var se *p1.StatusError
	switch {
	case errors.Is(err, p1.ErrNotFound):
		return huma.Error404NotFound("no data")
	case errors.As(err, &se) && se.Code >= 400 && se.Code < 500:
		return huma.Error400BadRequest(se.Body)
	default:
		return huma.Error502BadGateway("p1api unavailable", err)
	}
}
