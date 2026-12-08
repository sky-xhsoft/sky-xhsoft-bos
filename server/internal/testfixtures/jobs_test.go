package testfixtures

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"xh-sky/server/internal/system"
)

func TestWaitDelayAcceptsFrozenNumericWithoutFallingBack(t *testing.T) {
	for _, value := range []any{"5000", "5000.0000", json.Number("5000"), int64(5000)} {
		delay, err := waitDelay(value)
		if err != nil || delay != 5*time.Second {
			t.Fatal("fixed-scale numeric changed delay", value, delay, err)
		}
	}
	for _, value := range []any{"0", "5001", "1.5", "bad", "1e10000000", "1/1"} {
		if _, err := waitDelay(value); err == nil {
			t.Fatal("invalid delay accepted", value)
		}
	}
	if delay, err := waitDelay(nil); err != nil || delay != time.Second {
		t.Fatal("missing delay default", delay, err)
	}
}

func TestWaitHandlerHonorsCancellationAndFrozenParams(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (waitHandler{}).Run(ctx, nil, system.RunContext{Params: json.RawMessage(`{"delay_ms":"5000.0000"}`)}); !errors.Is(err, context.Canceled) {
		t.Fatal("handler ignored cancellation", err)
	}
	if _, err := (waitHandler{}).Run(context.Background(), nil, system.RunContext{Params: json.RawMessage(`{"delay_ms":"bad"}`)}); err == nil {
		t.Fatal("invalid parameter silently fell back")
	}
	if _, err := (waitHandler{}).Run(context.Background(), nil, system.RunContext{Params: json.RawMessage(`{"delay_ms":"1.0000"}`)}); err != nil {
		t.Fatal(err)
	}
}
