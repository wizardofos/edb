// Package p1 is a small client for the p1api REST service
// (https://github.com/wizardofos/p1api).
package p1

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// ErrNotFound is returned when p1api answers 404, for example when no
// reading has been received yet.
var ErrNotFound = errors.New("p1api: not found")

// Client talks to one p1api instance.
type Client struct {
	base string
	http *http.Client
}

// New returns a client for the p1api at base, such as "http://p1api:8080".
func New(base string) *Client {
	return &Client{base: base, http: &http.Client{Timeout: 10 * time.Second}}
}

// Reading is the subset of a p1api reading that edb uses. Energy is in kWh,
// power in kW, voltage in V and current in A.
type Reading struct {
	ID                     *int64     `json:"id"`
	ReceivedAt             time.Time  `json:"received_at"`
	MeterTimestamp         *time.Time `json:"meter_timestamp"`
	EnergyDeliveredTariff1 *float64   `json:"energy_delivered_tariff1"`
	EnergyDeliveredTariff2 *float64   `json:"energy_delivered_tariff2"`
	EnergyReturnedTariff1  *float64   `json:"energy_returned_tariff1"`
	EnergyReturnedTariff2  *float64   `json:"energy_returned_tariff2"`
	TariffIndicator        *int16     `json:"tariff_indicator"`
	PowerDelivered         *float64   `json:"power_delivered"`
	PowerReturned          *float64   `json:"power_returned"`
	VoltageL1              *float64   `json:"voltage_l1"`
	VoltageL2              *float64   `json:"voltage_l2"`
	VoltageL3              *float64   `json:"voltage_l3"`
	CurrentL1              *float64   `json:"current_l1"`
	CurrentL2              *float64   `json:"current_l2"`
	CurrentL3              *float64   `json:"current_l3"`
	PowerDeliveredL1       *float64   `json:"power_delivered_l1"`
	PowerDeliveredL2       *float64   `json:"power_delivered_l2"`
	PowerDeliveredL3       *float64   `json:"power_delivered_l3"`
	PowerReturnedL1        *float64   `json:"power_returned_l1"`
	PowerReturnedL2        *float64   `json:"power_returned_l2"`
	PowerReturnedL3        *float64   `json:"power_returned_l3"`
}

// GasLatest is the newest capture of one gas meter, from /api/v1/gas/latest.
type GasLatest struct {
	Channel            int16      `json:"channel"`
	EquipmentID        *string    `json:"equipment_id"`
	CapturedAt         time.Time  `json:"captured_at"`
	ValueM3            float64    `json:"value_m3"`
	PreviousCapturedAt *time.Time `json:"previous_captured_at"`
	DeltaM3            *float64   `json:"delta_m3"`
	FlowM3PerHour      *float64   `json:"flow_m3_per_hour"`
}

// EnergyUsage is electricity used and returned in one period, from /api/v1/energy/usage.
type EnergyUsage struct {
	PeriodStart         time.Time `json:"period_start"`
	PeriodEnd           time.Time `json:"period_end"`
	DeliveredKWh        float64   `json:"delivered_kwh"`
	ReturnedKWh         float64   `json:"returned_kwh"`
	NetKWh              float64   `json:"net_kwh"`
	DeliveredTariff1KWh float64   `json:"delivered_tariff1_kwh"`
	DeliveredTariff2KWh float64   `json:"delivered_tariff2_kwh"`
	ReturnedTariff1KWh  float64   `json:"returned_tariff1_kwh"`
	ReturnedTariff2KWh  float64   `json:"returned_tariff2_kwh"`
	Samples             int64     `json:"samples"`
}

// GasUsage is gas used in one period, from /api/v1/gas/usage.
type GasUsage struct {
	Channel       int16     `json:"channel"`
	PeriodStart   time.Time `json:"period_start"`
	PeriodEnd     time.Time `json:"period_end"`
	ConsumptionM3 float64   `json:"consumption_m3"`
	MeterEndM3    float64   `json:"meter_end_m3"`
	Samples       int64     `json:"samples"`
}

// UsageQuery selects periods for the usage endpoints.
type UsageQuery struct {
	Bucket string // hour, day, week, month or year
	TZ     string
	From   *time.Time
	To     *time.Time
	Limit  int
	Order  string // asc or desc
}

func (q UsageQuery) values() url.Values {
	v := url.Values{}
	if q.Bucket != "" {
		v.Set("bucket", q.Bucket)
	}
	if q.TZ != "" {
		v.Set("tz", q.TZ)
	}
	if q.From != nil {
		v.Set("from", q.From.UTC().Format(time.RFC3339))
	}
	if q.To != nil {
		v.Set("to", q.To.UTC().Format(time.RFC3339))
	}
	if q.Limit > 0 {
		v.Set("limit", fmt.Sprint(q.Limit))
	}
	if q.Order != "" {
		v.Set("order", q.Order)
	}
	return v
}

// Health reports whether p1api and its database answer.
func (c *Client) Health(ctx context.Context) error {
	return c.get(ctx, "/api/v1/health", nil, nil)
}

// LatestReading returns the most recent reading.
func (c *Client) LatestReading(ctx context.Context) (Reading, error) {
	var r Reading
	err := c.get(ctx, "/api/v1/readings/latest", nil, &r)
	return r, err
}

// Readings returns stored readings with a meter time in (from, to], oldest first.
func (c *Client) Readings(ctx context.Context, from, to time.Time, limit int) ([]Reading, error) {
	v := url.Values{}
	v.Set("from", from.UTC().Format(time.RFC3339))
	v.Set("to", to.UTC().Format(time.RFC3339))
	v.Set("order", "asc")
	v.Set("limit", fmt.Sprint(limit))
	var r []Reading
	err := c.get(ctx, "/api/v1/readings", v, &r)
	return r, err
}

// LatestGas returns the newest capture of every gas meter.
func (c *Client) LatestGas(ctx context.Context) ([]GasLatest, error) {
	var g []GasLatest
	err := c.get(ctx, "/api/v1/gas/latest", nil, &g)
	return g, err
}

// EnergyUsage returns electricity per period.
func (c *Client) EnergyUsage(ctx context.Context, q UsageQuery) ([]EnergyUsage, error) {
	var u []EnergyUsage
	err := c.get(ctx, "/api/v1/energy/usage", q.values(), &u)
	return u, err
}

// GasUsage returns gas per period.
func (c *Client) GasUsage(ctx context.Context, q UsageQuery) ([]GasUsage, error) {
	var u []GasUsage
	err := c.get(ctx, "/api/v1/gas/usage", q.values(), &u)
	return u, err
}

// StatusError is returned when p1api answers with an unexpected status.
type StatusError struct {
	Code int
	Body string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("p1api: HTTP %d: %s", e.Code, e.Body)
}

func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	u := c.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("p1api: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return &StatusError{Code: resp.StatusCode, Body: string(b)}
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("p1api: decode %s: %w", path, err)
	}
	return nil
}
