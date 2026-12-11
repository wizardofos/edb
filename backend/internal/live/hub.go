// Package live polls p1api for the latest reading and fans it out to every
// open browser stream. It only polls while at least one browser listens.
package live

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/wizardofos/edb/backend/internal/p1"
)

// Source is the part of the p1api client the hub needs.
type Source interface {
	LatestReading(ctx context.Context) (p1.Reading, error)
	LatestGas(ctx context.Context) ([]p1.GasLatest, error)
}

// Phase is the live state of one phase.
type Phase struct {
	Name        string   `json:"name"`
	VoltageV    *float64 `json:"voltage_v"`
	CurrentA    *float64 `json:"current_a"`
	DeliveredKW *float64 `json:"delivered_kw"`
	ReturnedKW  *float64 `json:"returned_kw"`
}

// Gas is the latest gas capture.
type Gas struct {
	ValueM3       float64   `json:"value_m3"`
	CapturedAt    time.Time `json:"captured_at"`
	FlowM3PerHour *float64  `json:"flow_m3_per_hour"`
}

// Snapshot is one message on the live stream.
type Snapshot struct {
	// Time is when the reading was received by p1api.
	Time time.Time `json:"time"`
	// Connected is false while p1api cannot be reached or has no reading yet.
	Connected bool   `json:"connected"`
	Error     string `json:"error,omitempty"`

	// DeliveredKW is power taken from the grid, ReturnedKW power sent back.
	DeliveredKW float64 `json:"delivered_kw"`
	ReturnedKW  float64 `json:"returned_kw"`
	// NetKW is DeliveredKW minus ReturnedKW: negative while exporting.
	NetKW  float64 `json:"net_kw"`
	Tariff *int16  `json:"tariff,omitempty"`
	Phases []Phase `json:"phases"`

	// Meter counters in kWh.
	DeliveredTotalKWh *float64 `json:"delivered_total_kwh,omitempty"`
	ReturnedTotalKWh  *float64 `json:"returned_total_kwh,omitempty"`

	Gas *Gas `json:"gas,omitempty"`
}

// Hub polls p1api and broadcasts snapshots.
type Hub struct {
	src         Source
	interval    time.Duration
	gasInterval time.Duration
	log         *slog.Logger

	mu    sync.Mutex
	subs  map[chan Snapshot]struct{}
	last  *Snapshot
	gas   *Gas
	gasAt time.Time
	wake  chan struct{}
}

// NewHub returns a hub that polls src every interval and gas every gasInterval.
func NewHub(src Source, interval, gasInterval time.Duration, log *slog.Logger) *Hub {
	return &Hub{
		src:         src,
		interval:    interval,
		gasInterval: gasInterval,
		log:         log,
		subs:        map[chan Snapshot]struct{}{},
		wake:        make(chan struct{}, 1),
	}
}

// Subscribe returns a channel of snapshots and a function that ends the
// subscription. The newest known snapshot, if any, is sent at once.
func (h *Hub) Subscribe() (<-chan Snapshot, func()) {
	ch := make(chan Snapshot, 1)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	if h.last != nil {
		ch <- *h.last
	}
	h.mu.Unlock()

	select {
	case h.wake <- struct{}{}:
	default:
	}

	var once sync.Once
	return ch, func() {
		once.Do(func() {
			h.mu.Lock()
			delete(h.subs, ch)
			h.mu.Unlock()
		})
	}
}

// Run polls until ctx ends.
func (h *Hub) Run(ctx context.Context) {
	t := time.NewTicker(h.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-h.wake:
		}
		if h.listeners() == 0 {
			continue
		}
		h.poll(ctx)
	}
}

func (h *Hub) listeners() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

func (h *Hub) poll(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if time.Since(h.gasAt) >= h.gasInterval {
		h.gasAt = time.Now()
		if gs, err := h.src.LatestGas(ctx); err == nil && len(gs) > 0 {
			g := gs[0]
			h.gas = &Gas{ValueM3: g.ValueM3, CapturedAt: g.CapturedAt, FlowM3PerHour: g.FlowM3PerHour}
		} else if err != nil && !errors.Is(err, p1.ErrNotFound) {
			h.log.Debug("gas poll failed", "err", err)
		}
	}

	r, err := h.src.LatestReading(ctx)
	var s Snapshot
	switch {
	case errors.Is(err, p1.ErrNotFound):
		s = Snapshot{Time: time.Now().UTC(), Error: "p1api has no reading yet", Phases: []Phase{}}
	case err != nil:
		h.log.Debug("reading poll failed", "err", err)
		s = Snapshot{Time: time.Now().UTC(), Error: "p1api unreachable", Phases: []Phase{}}
	default:
		s = FromReading(r)
	}
	s.Gas = h.gas
	h.broadcast(s)
}

func (h *Hub) broadcast(s Snapshot) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.last = &s
	for ch := range h.subs {
		// Keep only the newest snapshot for a slow listener.
		select {
		case <-ch:
		default:
		}
		ch <- s
	}
}

// FromReading turns a p1api reading into a snapshot.
func FromReading(r p1.Reading) Snapshot {
	s := Snapshot{
		Time:              r.ReceivedAt,
		Connected:         true,
		DeliveredKW:       val(r.PowerDelivered),
		ReturnedKW:        val(r.PowerReturned),
		Tariff:            r.TariffIndicator,
		DeliveredTotalKWh: sum(r.EnergyDeliveredTariff1, r.EnergyDeliveredTariff2),
		ReturnedTotalKWh:  sum(r.EnergyReturnedTariff1, r.EnergyReturnedTariff2),
		Phases:            []Phase{},
	}
	s.NetKW = s.DeliveredKW - s.ReturnedKW

	phases := []Phase{
		{"L1", r.VoltageL1, r.CurrentL1, r.PowerDeliveredL1, r.PowerReturnedL1},
		{"L2", r.VoltageL2, r.CurrentL2, r.PowerDeliveredL2, r.PowerReturnedL2},
		{"L3", r.VoltageL3, r.CurrentL3, r.PowerDeliveredL3, r.PowerReturnedL3},
	}
	for _, p := range phases {
		if p.VoltageV != nil || p.CurrentA != nil || p.DeliveredKW != nil || p.ReturnedKW != nil {
			s.Phases = append(s.Phases, p)
		}
	}
	return s
}

func val(f *float64) float64 {
	if f == nil {
		return 0
	}
	return *f
}

func sum(a, b *float64) *float64 {
	if a == nil && b == nil {
		return nil
	}
	t := val(a) + val(b)
	return &t
}
