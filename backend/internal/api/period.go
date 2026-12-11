package api

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"golang.org/x/sync/errgroup"

	"github.com/wizardofos/edb/backend/internal/p1"
)

// Period is a calendar day, month or year in the configured time zone.
type Period struct {
	Kind   string    // day, month or year
	Start  time.Time // inclusive
	End    time.Time // exclusive
	Bucket string    // hour, day or month
}

// PeriodFor returns the period of kind that contains t, in loc.
func PeriodFor(kind string, t time.Time, loc *time.Location) (Period, error) {
	t = t.In(loc)
	y, m, d := t.Date()
	switch kind {
	case "day":
		s := time.Date(y, m, d, 0, 0, 0, 0, loc)
		return Period{kind, s, s.AddDate(0, 0, 1), "hour"}, nil
	case "month":
		s := time.Date(y, m, 1, 0, 0, 0, 0, loc)
		return Period{kind, s, s.AddDate(0, 1, 0), "day"}, nil
	case "year":
		s := time.Date(y, 1, 1, 0, 0, 0, 0, loc)
		return Period{kind, s, s.AddDate(1, 0, 0), "month"}, nil
	}
	return Period{}, fmt.Errorf("unknown period %q", kind)
}

// Prev and Next return the neighbouring periods.
func (p Period) Prev() Period {
	q, _ := PeriodFor(p.Kind, p.Start.Add(-time.Nanosecond), p.Start.Location())
	return q
}

func (p Period) Next() Period {
	q, _ := PeriodFor(p.Kind, p.End, p.Start.Location())
	return q
}

// BucketStarts lists the start of every bucket in the period, in order.
// Hours are stepped in absolute time so DST days get 23 or 25 of them.
func (p Period) BucketStarts() []time.Time {
	var out []time.Time
	for t := p.Start; t.Before(p.End); {
		out = append(out, t)
		switch p.Bucket {
		case "hour":
			t = t.Add(time.Hour)
		case "day":
			y, m, d := t.Date()
			t = time.Date(y, m, d+1, 0, 0, 0, 0, t.Location())
		default:
			y, m, _ := t.Date()
			t = time.Date(y, m+1, 1, 0, 0, 0, 0, t.Location())
		}
	}
	return out
}

// Date is the period's start as YYYY-MM-DD, the form the date parameter takes.
func (p Period) Date() string { return p.Start.Format(time.DateOnly) }

// PeriodInput selects one period.
type PeriodInput struct {
	Kind string `path:"kind" enum:"day,month,year"`
	Date string `query:"date" doc:"Any date inside the period, YYYY-MM-DD. Default: today." pattern:"^\\d{4}-\\d{2}-\\d{2}$"`
}

// Totals are the sums over a period or bucket.
type Totals struct {
	DeliveredKWh        float64 `json:"delivered_kwh"`
	ReturnedKWh         float64 `json:"returned_kwh"`
	NetKWh              float64 `json:"net_kwh"`
	DeliveredTariff1KWh float64 `json:"delivered_tariff1_kwh"`
	DeliveredTariff2KWh float64 `json:"delivered_tariff2_kwh"`
	ReturnedTariff1KWh  float64 `json:"returned_tariff1_kwh"`
	ReturnedTariff2KWh  float64 `json:"returned_tariff2_kwh"`
	GasM3               float64 `json:"gas_m3"`
}

func (t *Totals) add(o Totals) {
	t.DeliveredKWh += o.DeliveredKWh
	t.ReturnedKWh += o.ReturnedKWh
	t.NetKWh += o.NetKWh
	t.DeliveredTariff1KWh += o.DeliveredTariff1KWh
	t.DeliveredTariff2KWh += o.DeliveredTariff2KWh
	t.ReturnedTariff1KWh += o.ReturnedTariff1KWh
	t.ReturnedTariff2KWh += o.ReturnedTariff2KWh
	t.GasM3 += o.GasM3
}

func (t *Totals) round() {
	// Meters resolve 0.001 kWh and 0.001 m³; sums of floats should not show more.
	for _, v := range []*float64{&t.DeliveredKWh, &t.ReturnedKWh, &t.NetKWh, &t.DeliveredTariff1KWh, &t.DeliveredTariff2KWh, &t.ReturnedTariff1KWh, &t.ReturnedTariff2KWh, &t.GasM3} {
		*v = math.Round(*v*1000) / 1000
	}
}

// Bucket is one bar of a period chart.
type Bucket struct {
	Start   time.Time `json:"start"`
	End     time.Time `json:"end"`
	HasData bool      `json:"has_data"`
	Totals
}

// PeriodBody is the body of /api/period/{kind}.
type PeriodBody struct {
	Kind    string    `json:"kind"`
	TZ      string    `json:"tz"`
	Date    string    `json:"date"`
	Start   time.Time `json:"start"`
	End     time.Time `json:"end"`
	Bucket  string    `json:"bucket"`
	Prev    string    `json:"prev"`
	Next    *string   `json:"next" doc:"Null when the next period lies in the future"`
	Current bool      `json:"current" doc:"True when the period contains now"`
	HasData bool      `json:"has_data"`
	Totals  Totals    `json:"totals"`
	Buckets []Bucket  `json:"buckets"`
}

// PeriodOutput wraps PeriodBody.
type PeriodOutput struct{ Body PeriodBody }

func registerPeriod(api huma.API, d Deps) {
	now := d.Now
	if now == nil {
		now = time.Now
	}
	loc, err := time.LoadLocation(d.TZ)
	if err != nil {
		loc = time.UTC
	}

	huma.Register(api, huma.Operation{
		OperationID: "period",
		Method:      http.MethodGet,
		Path:        "/api/period/{kind}",
		Summary:     "Electricity and gas for one day (per hour), month (per day) or year (per month)",
		Tags:        []string{"Usage"},
	}, func(ctx context.Context, in *PeriodInput) (*PeriodOutput, error) {
		at := now()
		if in.Date != "" {
			t, err := time.ParseInLocation(time.DateOnly, in.Date, loc)
			if err != nil {
				return nil, huma.Error422UnprocessableEntity("date must be YYYY-MM-DD")
			}
			at = t
		}
		p, err := PeriodFor(in.Kind, at, loc)
		if err != nil {
			return nil, huma.Error422UnprocessableEntity(err.Error())
		}

		var (
			energy []p1.EnergyUsage
			gas    []p1.GasUsage
		)
		q := p1.UsageQuery{Bucket: p.Bucket, TZ: d.TZ, From: &p.Start, To: &p.End, Limit: 1000, Order: "asc"}
		g, gctx := errgroup.WithContext(ctx)
		g.Go(func() (err error) { energy, err = d.P1.EnergyUsage(gctx, q); return ignoreNotFound(err) })
		g.Go(func() (err error) { gas, err = d.P1.GasUsage(gctx, q); return ignoreNotFound(err) })
		if err := g.Wait(); err != nil {
			return nil, upstreamError(err)
		}

		body := BuildPeriod(p, energy, gas)
		body.TZ = d.TZ
		n := now()
		if !p.Next().Start.After(n) {
			s := p.Next().Date()
			body.Next = &s
		}
		body.Current = !n.Before(p.Start) && n.Before(p.End)
		return &PeriodOutput{Body: body}, nil
	})
}

func ignoreNotFound(err error) error {
	if errors.Is(err, p1.ErrNotFound) {
		return nil
	}
	return err
}

// BuildPeriod fills every bucket of p from the usage rows, matching rows to
// buckets by start instant, and sums the totals.
func BuildPeriod(p Period, energy []p1.EnergyUsage, gas []p1.GasUsage) PeriodBody {
	starts := p.BucketStarts()
	idx := make(map[int64]int, len(starts))
	buckets := make([]Bucket, len(starts))
	for i, s := range starts {
		end := p.End
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		buckets[i] = Bucket{Start: s, End: end}
		idx[s.Unix()] = i
	}

	for _, e := range energy {
		i, ok := idx[e.PeriodStart.Unix()]
		if !ok {
			continue
		}
		b := &buckets[i]
		b.HasData = true
		b.add(Totals{
			DeliveredKWh: e.DeliveredKWh, ReturnedKWh: e.ReturnedKWh, NetKWh: e.NetKWh,
			DeliveredTariff1KWh: e.DeliveredTariff1KWh, DeliveredTariff2KWh: e.DeliveredTariff2KWh,
			ReturnedTariff1KWh: e.ReturnedTariff1KWh, ReturnedTariff2KWh: e.ReturnedTariff2KWh,
		})
	}
	for _, gu := range gas {
		i, ok := idx[gu.PeriodStart.Unix()]
		if !ok {
			continue
		}
		buckets[i].HasData = true
		buckets[i].GasM3 += gu.ConsumptionM3
	}

	body := PeriodBody{
		Kind: p.Kind, Date: p.Date(), Start: p.Start, End: p.End, Bucket: p.Bucket,
		Prev: p.Prev().Date(), Buckets: buckets,
	}
	for i := range buckets {
		buckets[i].round()
		body.Totals.add(buckets[i].Totals)
		body.HasData = body.HasData || buckets[i].HasData
	}
	body.Totals.round()
	return body
}
