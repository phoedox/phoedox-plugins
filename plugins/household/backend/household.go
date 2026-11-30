package main

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// Household overview (moved from the Phoedox core, ADR-0046 and ADR-0087):
// inventory value, warranties and the yearly power cost of the entries that
// carry price, purchase date, warranty or power fields.

// Host is the part of the host API the plugin uses (main.go for WASM, a
// fake in the tests).
type Host interface {
	Subgraph() (pdk.Subgraph, error)
	Settings(out any) error
	Notify(n pdk.Notice) (pdk.NoticeResult, error)
}

// Item is one entry of the household overview.
type Item struct {
	Slug          string  `json:"slug"`
	Name          string  `json:"name"`
	Kind          string  `json:"kind"`
	Price         float64 `json:"price,omitempty"`
	PurchaseDate  string  `json:"purchaseDate,omitempty"`
	WarrantyUntil string  `json:"warrantyUntil,omitempty"`
	// WarrantyDays is the number of days left (negative: expired).
	WarrantyDays *int    `json:"warrantyDays,omitempty"`
	Power        float64 `json:"power,omitempty"`   // W while in use
	Standby      float64 `json:"standby,omitempty"` // W otherwise
	Hours        float64 `json:"hours,omitempty"`   // hours in use per day
	KWh          float64 `json:"kwh"`               // per year
	Cost         float64 `json:"cost"`              // per year, in the price's currency
}

// Household is the overview of a project.
type Household struct {
	Items       []Item  `json:"items"`
	Value       float64 `json:"value"`
	KWh         float64 `json:"kwh"`
	Cost        float64 `json:"cost"`
	PricePerKWh float64 `json:"pricePerKwh"` // in currency units (e.g. 0.32 €)
	Expiring    int     `json:"expiring"`    // warranties ending within 60 days
}

// Options are the plugin's settings per project (schemas/settings.json).
type Options struct {
	PowerPrice float64 `json:"power_price"`
}

const (
	// DefaultPowerPrice is the electricity price per kWh without a setting.
	DefaultPowerPrice = 0.35
	// ExpiringDays counts warranties as "ending soon" in the overview.
	ExpiringDays = 60
	// RemindDays is how long before its end a warranty is reminded of.
	RemindDays = 30
)

func num(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case string:
		f, _ := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(x), ",", "."), 64)
		return f
	}
	return 0
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }

// yearlyKWh: in use for hours a day, on standby the rest.
func yearlyKWh(power, standby, hours float64) float64 {
	if hours <= 0 && power > 0 && standby == 0 {
		hours = 24 // a device without hours runs all day (router, fridge)
	}
	hours = math.Min(math.Max(hours, 0), 24)
	return (power*hours + standby*(24-hours)) * 365 / 1000
}

// itemOf turns an entry into an overview item; ok is false for entries
// without any household field.
func itemOf(e pdk.Entity, price float64, now time.Time) (Item, bool) {
	a := e.Attrs
	it := Item{Slug: e.Slug, Name: e.Name, Kind: e.Kind, Price: num(a["price"]), Power: num(a["power"]), Standby: num(a["standby"]), Hours: num(a["hours_per_day"])}
	it.PurchaseDate, _ = a["purchase_date"].(string)
	it.WarrantyUntil, _ = a["warranty_until"].(string)
	if e.Kind == "smart_plug" {
		it.Power = 0 // a smart plug's "power" is what it measures, not what it uses
	}
	if it.Price == 0 && it.PurchaseDate == "" && it.WarrantyUntil == "" && it.Power == 0 && it.Standby == 0 {
		return it, false
	}
	if d, err := time.Parse(time.DateOnly, it.WarrantyUntil); err == nil {
		days := int(math.Ceil(d.Sub(now.UTC().Truncate(24*time.Hour)).Hours() / 24))
		it.WarrantyDays = &days
	}
	it.KWh = round2(yearlyKWh(it.Power, it.Standby, it.Hours))
	it.Cost = round2(it.KWh * price)
	return it, true
}

// powerPrice is the project's electricity price per kWh: the setting when
// it is sensible (0 < price ≤ 10), else the default.
func powerPrice(h Host) float64 {
	var o Options
	if err := h.Settings(&o); err == nil && o.PowerPrice > 0 && o.PowerPrice <= 10 {
		return o.PowerPrice
	}
	return DefaultPowerPrice
}

// items lists the entries of the project with household fields, by name.
func items(h Host, price float64, now time.Time) ([]Item, error) {
	g, err := h.Subgraph()
	if err != nil {
		return nil, err
	}
	out := []Item{}
	for _, e := range g.Entities {
		if it, ok := itemOf(e, price, now); ok {
			out = append(out, it)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// Overview returns the household overview of the project (readers): the
// items by yearly power cost, the totals and the warranties ending soon.
func Overview(h Host, now time.Time) (Household, error) {
	out := Household{Items: []Item{}, PricePerKWh: powerPrice(h)}
	list, err := items(h, out.PricePerKWh, now)
	if err != nil {
		return out, err
	}
	for _, it := range list {
		out.Items = append(out.Items, it)
		out.Value += it.Price
		out.KWh += it.KWh
		out.Cost += it.Cost
		if it.WarrantyDays != nil && *it.WarrantyDays >= 0 && *it.WarrantyDays <= ExpiringDays {
			out.Expiring++
		}
	}
	out.Value, out.KWh, out.Cost = round2(out.Value), round2(out.KWh), round2(out.Cost)
	sort.SliceStable(out.Items, func(i, j int) bool { return out.Items[i].Cost > out.Items[j].Cost })
	return out, nil
}

// Reminder is the notice for a warranty that ends soon: to the entry's
// responsible person (else the project owners), once per entry and date.
func Reminder(it Item) pdk.Notice {
	body := fmt.Sprintf("The warranty ends in %d days. Receipts and the warranty card can be attached to the entry as files.", *it.WarrantyDays)
	if *it.WarrantyDays == 0 {
		body = "The warranty ends today. Receipts and the warranty card can be attached to the entry as files."
	} else if *it.WarrantyDays == 1 {
		body = "The warranty ends tomorrow. Receipts and the warranty card can be attached to the entry as files."
	}
	return pdk.Notice{
		Entity: it.Slug,
		Title:  fmt.Sprintf("Warranty of %s ends on %s", it.Name, it.WarrantyUntil),
		Body:   body,
		Link:   "e/" + it.Slug,
		Key:    "warranty:" + it.Slug + ":" + it.WarrantyUntil,
	}
}

// RemindWarranties sends a notice for every warranty that ends within
// RemindDays and has not passed (the host sends each key only once). It
// returns how many notices went out.
func RemindWarranties(h Host, now time.Time) (int, error) {
	list, err := items(h, 0, now)
	if err != nil {
		return 0, err
	}
	sent := 0
	var first error
	for _, it := range list {
		if it.WarrantyDays == nil || *it.WarrantyDays < 0 || *it.WarrantyDays > RemindDays {
			continue
		}
		r, err := h.Notify(Reminder(it))
		switch {
		case pdk.IsCode(err, "quota"):
			// At most 50 notices a day per project: the rest follow tomorrow.
			return sent, nil
		case err != nil:
			if first == nil {
				first = fmt.Errorf("warranty of %s: %w", it.Slug, err)
			}
		case !r.Seen:
			sent++
		}
	}
	return sent, first
}
