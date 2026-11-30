//go:build wasip1

// Backend of the household plugin: the overview tool and the daily warranty
// reminders. The logic is in household.go (testable without WASM).
package main

import (
	"time"

	"github.com/phoedox/phoedox-sdk/go/pdk"
)

func main() {}

type host struct{}

func (host) Subgraph() (pdk.Subgraph, error) { return pdk.Graph.Subgraph() }

func (host) Settings(out any) error { return pdk.Settings(out) }

func (host) Notify(n pdk.Notice) (pdk.NoticeResult, error) { return pdk.Notify(n) }

//go:wasmexport tool
func tool() int32 {
	return pdk.HandleTool(func(tc pdk.ToolCall) (any, error) { return RunTool(host{}, tc, time.Now()) })
}

//go:wasmexport on_event
func onEvent() int32 {
	return pdk.HandleEvent(func(ev pdk.Event) error { return OnEvent(host{}, ev, time.Now()) })
}
