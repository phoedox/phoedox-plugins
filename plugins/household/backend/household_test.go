package main

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// fakeHost keeps the project's entries and settings and sends notices once
// per key, like the host.
type fakeHost struct {
	entities []pdk.Entity
	settings map[string]any
	sent     []pdk.Notice
	seen     map[string]bool
	quota    int // notices before the host answers "quota" (0: no limit)
}

func (f *fakeHost) Subgraph() (pdk.Subgraph, error) {
	return pdk.Subgraph{Entities: f.entities}, nil
}

func (f *fakeHost) Settings(out any) error {
	b, _ := json.Marshal(f.settings)
	return json.Unmarshal(b, out)
}

func (f *fakeHost) Notify(n pdk.Notice) (pdk.NoticeResult, error) {
	if f.seen == nil {
		f.seen = map[string]bool{}
	}
	if f.seen[n.Key] {
		return pdk.NoticeResult{Seen: true}, nil
	}
	if f.quota > 0 && len(f.sent) >= f.quota {
		return pdk.NoticeResult{}, &pdk.HostError{Code: "quota", Message: "too many notices today"}
	}
	f.seen[n.Key] = true
	f.sent = append(f.sent, n)
	return pdk.NoticeResult{Sent: 1}, nil
}

var now = time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)

func day(days int) string { return now.AddDate(0, 0, days).Format(time.DateOnly) }

func demo() *fakeHost {
	ent := func(slug, name, kind string, attrs map[string]any) pdk.Entity {
		return pdk.Entity{ID: "id-" + slug, Slug: slug, Name: name, Kind: kind, Attrs: attrs}
	}
	return &fakeHost{entities: []pdk.Entity{
		ent("fridge", "Fridge", "appliance", map[string]any{"price": 899.0, "warranty_until": day(20), "power": 20.0}),
		ent("washer", "Washer", "appliance", map[string]any{"price": "600", "power": 2000.0, "standby": 1.0, "hours_per_day": 1.0}),
		ent("router", "Router", "router", nil),
		ent("plug", "Plug", "smart_plug", map[string]any{"power": 15.0}),
	}}
}

func TestHousehold(t *testing.T) {
	h := demo()
	o, err := Overview(h, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Items) != 2 || o.Value != 1499 || o.Expiring != 1 || o.PricePerKWh != DefaultPowerPrice {
		t.Fatalf("household: %+v", o)
	}
	// Fridge: 20 W all day = 175.2 kWh; washer: 2000 W × 1 h + 1 W × 23 h a day = 738.4 kWh.
	byName := map[string]Item{}
	for _, it := range o.Items {
		byName[it.Name] = it
	}
	if byName["Fridge"].KWh != 175.2 || byName["Washer"].KWh != 738.4 || o.Items[0].Name != "Washer" {
		t.Fatalf("energy: %+v", o.Items)
	}
	if d := byName["Fridge"].WarrantyDays; d == nil || *d != 20 {
		t.Fatalf("warranty days: %v", d)
	}
	if o.KWh != 913.6 || o.Cost != round2(175.2*0.35)+round2(738.4*0.35) {
		t.Fatalf("totals: %+v", o)
	}

	// The price per kWh is the plugin's setting; senseless values fall back to the default.
	for price, want := range map[float64]float64{0.3: 0.3, 0: DefaultPowerPrice, -1: DefaultPowerPrice, 11: DefaultPowerPrice} {
		h.settings = map[string]any{"power_price": price}
		if o, _ = Overview(h, now); o.PricePerKWh != want {
			t.Fatalf("price %v: %v", price, o.PricePerKWh)
		}
	}
	h.settings = map[string]any{"power_price": 0.3}
	if o, _ = Overview(h, now); o.Cost != round2(913.6*0.3) {
		t.Fatalf("cost: %v", o.Cost)
	}
}

func TestOverviewJSON(t *testing.T) {
	o, err := RunTool(demo(), pdk.ToolCall{Name: "household.overview", Args: json.RawMessage(`{}`)}, now)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(o)
	var top map[string]any
	if err := json.Unmarshal(b, &top); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"items", "value", "kwh", "cost", "pricePerKwh", "expiring"} {
		if _, ok := top[k]; !ok {
			t.Errorf("missing %s in %s", k, b)
		}
	}
	fridge := top["items"].([]any)[1].(map[string]any)
	for _, k := range []string{"slug", "name", "kind", "price", "warrantyUntil", "warrantyDays", "power", "kwh", "cost"} {
		if _, ok := fridge[k]; !ok {
			t.Errorf("missing item field %s in %v", k, fridge)
		}
	}
	if _, err := RunTool(demo(), pdk.ToolCall{Name: "household.nope"}, now); err == nil {
		t.Fatal("unknown tool")
	}
}

func TestEnergy(t *testing.T) {
	for _, c := range []struct{ power, standby, hours, want float64 }{
		{20, 0, 0, 175.2},   // runs all day
		{100, 0, 2, 73},     // 2 h a day
		{0, 2, 0, 17.52},    // standby only
		{50, 1, 30, 438},    // more than 24 h counts as 24 h
		{2000, 1, 1, 738.4}, // washer
		{0, 0, 0, 0},        // nothing
		{60, 0.5, -3, 4.38}, // negative hours count as 0: standby all day
	} {
		if got := round2(yearlyKWh(c.power, c.standby, c.hours)); got != c.want {
			t.Errorf("yearlyKWh(%v, %v, %v) = %v, want %v", c.power, c.standby, c.hours, got, c.want)
		}
	}
	if num("1,5") != 1.5 || num(" 42 ") != 42 || num(nil) != 0 || num(true) != 0 || num(3) != 3 {
		t.Fatal("num")
	}
}

func TestWarrantyDays(t *testing.T) {
	h := &fakeHost{entities: []pdk.Entity{
		{Slug: "tv", Name: "TV", Kind: "device", Attrs: map[string]any{"warranty_until": day(-3)}},
		{Slug: "oven", Name: "Oven", Kind: "appliance", Attrs: map[string]any{"warranty_until": day(0)}},
		{Slug: "nas", Name: "NAS", Kind: "server", Attrs: map[string]any{"warranty_until": day(61)}},
		{Slug: "lamp", Name: "Lamp", Kind: "device", Attrs: map[string]any{"purchase_date": "2024-03-01", "warranty_until": "soon"}},
	}}
	o, err := Overview(h, now)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]*int{}
	for _, it := range o.Items {
		got[it.Slug] = it.WarrantyDays
	}
	if *got["tv"] != -3 || *got["oven"] != 0 || *got["nas"] != 61 || got["lamp"] != nil || o.Expiring != 1 {
		t.Fatalf("warranty days: tv %v oven %v nas %v lamp %v expiring %d", *got["tv"], *got["oven"], *got["nas"], got["lamp"], o.Expiring)
	}
}

func TestRemindWarranties(t *testing.T) {
	h := demo()
	h.entities = append(h.entities,
		pdk.Entity{Slug: "tv", Name: "TV", Kind: "device", Attrs: map[string]any{"warranty_until": day(-1)}},
		pdk.Entity{Slug: "nas", Name: "NAS", Kind: "server", Attrs: map[string]any{"warranty_until": day(31)}},
		pdk.Entity{Slug: "oven", Name: "Oven", Kind: "appliance", Attrs: map[string]any{"warranty_until": day(30)}},
	)
	ev := pdk.Event{Type: "schedule", Project: "home", At: now}
	if err := OnEvent(h, ev, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if len(h.sent) != 2 {
		t.Fatalf("notices: %+v", h.sent)
	}
	want := pdk.Notice{Entity: "fridge", Title: "Warranty of Fridge ends on " + day(20), Link: "e/fridge", Key: "warranty:fridge:" + day(20)}
	got := h.sent[0]
	if got.Entity != want.Entity || got.Title != want.Title || got.Link != want.Link || got.Key != want.Key || got.Body == "" {
		t.Fatalf("notice: %+v", got)
	}
	if h.sent[1].Key != "warranty:oven:"+day(30) {
		t.Fatalf("second notice: %+v", h.sent[1])
	}

	// Once per entry and date: the next days send nothing again …
	for d := 1; d <= 3; d++ {
		ev.At = now.AddDate(0, 0, d)
		if err := OnEvent(h, ev, time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	if len(h.sent) != 3 || h.sent[2].Entity != "nas" {
		// … except the NAS, whose warranty is within 30 days from the next day on.
		t.Fatalf("after three days: %+v", h.sent)
	}
	// … but a new warranty date is reminded of again.
	h.entities[0].Attrs["warranty_until"] = day(25)
	ev.At = now.AddDate(0, 0, 4)
	if err := OnEvent(h, ev, time.Time{}); err != nil || len(h.sent) != 4 || h.sent[3].Key != "warranty:fridge:"+day(25) {
		t.Fatalf("new date: %v %+v", err, h.sent)
	}

	// Other events do nothing.
	if err := OnEvent(h, pdk.Event{Type: "entity.saved", At: now}, now); err != nil || len(h.sent) != 4 {
		t.Fatal("entity.saved sent notices")
	}
}

func TestRemindQuota(t *testing.T) {
	h := &fakeHost{quota: 1}
	for _, s := range []string{"a", "b", "c"} {
		h.entities = append(h.entities, pdk.Entity{Slug: s, Name: s, Kind: "device", Attrs: map[string]any{"warranty_until": day(5)}})
	}
	n, err := RemindWarranties(h, now)
	if err != nil || n != 1 {
		t.Fatalf("quota: %d %v", n, err)
	}
	// The next day the others follow.
	h.quota = 0
	if n, err = RemindWarranties(h, now.AddDate(0, 0, 1)); err != nil || n != 2 {
		t.Fatalf("next day: %d %v", n, err)
	}
}

func TestReminderText(t *testing.T) {
	for days, want := range map[int]string{0: "The warranty ends today.", 1: "The warranty ends tomorrow.", 12: "The warranty ends in 12 days."} {
		d := days
		n := Reminder(Item{Slug: "x", Name: "X", WarrantyUntil: "2026-07-01", WarrantyDays: &d})
		if len(n.Body) < len(want) || n.Body[:len(want)] != want {
			t.Errorf("%d days: %q", days, n.Body)
		}
	}
}
