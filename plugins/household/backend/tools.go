package main

import (
	"fmt"
	"time"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

// RunTool answers the plugin's tools.
func RunTool(h Host, tc pdk.ToolCall, now time.Time) (any, error) {
	switch tc.Name {
	case "household.overview":
		return Overview(h, now)
	}
	return nil, fmt.Errorf("unknown tool %q", tc.Name)
}

// OnEvent handles the daily schedule: warranty reminders. The event's time
// (the host's clock) wins over now.
func OnEvent(h Host, ev pdk.Event, now time.Time) error {
	if ev.Type != "schedule" {
		return nil
	}
	if !ev.At.IsZero() {
		now = ev.At
	}
	_, err := RemindWarranties(h, now)
	return err
}
