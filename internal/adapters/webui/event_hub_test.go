package webui

import (
	"testing"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore"
)

func TestWebUIEventIDRoundTrip(t *testing.T) {
	event := appcore.ProbeEvent{TaskID: "task/with spaces", Seq: 17}
	raw := encodeWebUIEventID(event)
	taskID, seq, ok := decodeWebUIEventID(raw)
	if !ok || taskID != event.TaskID || seq != event.Seq {
		t.Fatalf("decodeWebUIEventID(%q) = (%q, %d, %v), want (%q, %d, true)", raw, taskID, seq, ok, event.TaskID, event.Seq)
	}
}

func TestWebUIEventHubReplaysOnlyMissingTaskEvents(t *testing.T) {
	hub := newWebUIEventHub()
	hub.publish(appcore.ProbeEvent{TaskID: "task-a", Seq: 1})
	hub.publish(appcore.ProbeEvent{TaskID: "task-b", Seq: 1})
	hub.publish(appcore.ProbeEvent{TaskID: "task-a", Seq: 2})
	hub.publish(appcore.ProbeEvent{TaskID: "task-a", Seq: 3})

	_, replay, unsubscribe := hub.subscribeAfter(encodeWebUIEventID(appcore.ProbeEvent{TaskID: "task-a", Seq: 1}))
	defer unsubscribe()
	if len(replay) != 2 || replay[0].Seq != 2 || replay[1].Seq != 3 {
		t.Fatalf("replay = %#v, want task-a seq 2 and 3", replay)
	}
	for _, event := range replay {
		if event.TaskID != "task-a" {
			t.Fatalf("replayed unrelated task event: %#v", event)
		}
	}
}

func TestEnqueueWebUIEventDropsOldestToKeepNewest(t *testing.T) {
	ch := make(chan appcore.ProbeEvent, 2)
	enqueueWebUIEvent(ch, appcore.ProbeEvent{Event: "probe.speed", Seq: 1})
	enqueueWebUIEvent(ch, appcore.ProbeEvent{Event: "probe.speed", Seq: 2})
	enqueueWebUIEvent(ch, appcore.ProbeEvent{Event: "probe.speed", Seq: 3})

	if len(ch) != 2 {
		t.Fatalf("queued = %d, want 2", len(ch))
	}
	first := <-ch
	second := <-ch
	if first.Seq != 2 || second.Seq != 3 {
		t.Fatalf("queued seq = %d,%d, want 2,3", first.Seq, second.Seq)
	}
}

func TestWebUIEventHubKeepsHistoryPerTask(t *testing.T) {
	hub := newWebUIEventHub()
	hub.publish(appcore.ProbeEvent{Event: "probe.completed", TaskID: "task-a", Seq: 1})
	for seq := 1; seq <= webUIEventHistoryLimit; seq++ {
		hub.publish(appcore.ProbeEvent{Event: "probe.speed", TaskID: "task-b", Seq: seq})
	}
	_, replay, unsubscribe := hub.subscribeAfter(encodeWebUIEventID(appcore.ProbeEvent{TaskID: "task-a", Seq: 0}))
	defer unsubscribe()
	if len(replay) != 1 || replay[0].TaskID != "task-a" || replay[0].Event != "probe.completed" {
		t.Fatalf("replay = %#v, want task-a terminal event", replay)
	}
}

func TestEnqueueWebUIEventPreservesTerminalEvents(t *testing.T) {
	ch := make(chan appcore.ProbeEvent, 2)
	enqueueWebUIEvent(ch, appcore.ProbeEvent{Event: "probe.speed", Seq: 1})
	enqueueWebUIEvent(ch, appcore.ProbeEvent{Event: "probe.completed", Seq: 2})
	enqueueWebUIEvent(ch, appcore.ProbeEvent{Event: "probe.speed", Seq: 3})
	if len(ch) != 2 {
		t.Fatalf("queued = %d, want 2", len(ch))
	}
	first := <-ch
	second := <-ch
	if first.Event != "probe.completed" || first.Seq != 2 || second.Event != "probe.speed" || second.Seq != 3 {
		t.Fatalf("queued = %#v,%#v, want terminal seq 2 then speed seq 3", first, second)
	}
}

func TestWebUIEventHubSkipsConfigUpdatedHistory(t *testing.T) {
	hub := newWebUIEventHub()
	hub.publish(appcore.ProbeEvent{Event: "config.updated", Seq: 1})
	if len(hub.history[""]) != 0 {
		t.Fatalf("config.updated should not be stored in replay history: %#v", hub.history[""])
	}
	_, replay, unsubscribe := hub.subscribeAfter(encodeWebUIEventID(appcore.ProbeEvent{TaskID: "", Seq: 0}))
	defer unsubscribe()
	if len(replay) != 0 {
		t.Fatalf("replay = %#v, want empty", replay)
	}
}
