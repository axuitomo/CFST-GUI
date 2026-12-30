package webui

import (
	"encoding/base64"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore"
)

const (
	webUIEventHistoryLimit     = 512
	webUIEventHistoryTaskLimit = 16
	maxWebUIEventSubscribers   = 64
)

type webUIEventHub struct {
	mu             sync.Mutex
	maxSubscribers int
	subscribers    map[chan appcore.ProbeEvent]struct{}
	history        map[string][]appcore.ProbeEvent
	historyTasks   []string
}

func newWebUIEventHub() *webUIEventHub {
	return &webUIEventHub{
		history:        make(map[string][]appcore.ProbeEvent),
		maxSubscribers: maxWebUIEventSubscribers,
		subscribers:    make(map[chan appcore.ProbeEvent]struct{}),
	}
}

func (h *webUIEventHub) publish(event appcore.ProbeEvent) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.appendHistoryLocked(event)
	for ch := range h.subscribers {
		enqueueWebUIEvent(ch, event)
	}
}

func (h *webUIEventHub) appendHistoryLocked(event appcore.ProbeEvent) {
	if event.Event == "config.updated" {
		return
	}
	if h.history == nil {
		h.history = make(map[string][]appcore.ProbeEvent)
	}
	taskID := strings.TrimSpace(event.TaskID)
	entries := append(h.history[taskID], event)
	if len(entries) > webUIEventHistoryLimit {
		entries = append([]appcore.ProbeEvent(nil), entries[len(entries)-webUIEventHistoryLimit:]...)
	}
	h.history[taskID] = entries
	if slices.Contains(h.historyTasks, taskID) {
		return
	}
	h.historyTasks = append(h.historyTasks, taskID)
	if len(h.historyTasks) > webUIEventHistoryTaskLimit {
		oldest := h.historyTasks[0]
		h.historyTasks = h.historyTasks[1:]
		delete(h.history, oldest)
	}
}

func isTerminalWebUIEvent(event appcore.ProbeEvent) bool {
	switch event.Event {
	case "probe.cancelled", "probe.completed", "probe.failed":
		return true
	default:
		return false
	}
}

func enqueueWebUIEvent(ch chan appcore.ProbeEvent, event appcore.ProbeEvent) {
	select {
	case ch <- event:
		return
	default:
	}
	buffered := make([]appcore.ProbeEvent, 0, cap(ch))
	for {
		select {
		case queued := <-ch:
			buffered = append(buffered, queued)
		default:
			goto drained
		}
	}
drained:
	drop := -1
	for index, queued := range buffered {
		if !isTerminalWebUIEvent(queued) {
			drop = index
			break
		}
	}
	if drop < 0 {
		if !isTerminalWebUIEvent(event) {
			return
		}
		drop = 0
	}
	if drop >= 0 && drop < len(buffered) {
		buffered = append(buffered[:drop], buffered[drop+1:]...)
	}
	for _, queued := range buffered {
		ch <- queued
	}
	select {
	case ch <- event:
	default:
	}
}

func (h *webUIEventHub) subscribeAfter(lastEventID string) (<-chan appcore.ProbeEvent, []appcore.ProbeEvent, func()) {
	ch, replay, unsubscribe, _ := h.trySubscribeAfter(lastEventID)
	return ch, replay, unsubscribe
}

func (h *webUIEventHub) trySubscribeAfter(lastEventID string) (<-chan appcore.ProbeEvent, []appcore.ProbeEvent, func(), bool) {
	ch := make(chan appcore.ProbeEvent, 256)
	if h == nil {
		return ch, nil, func() { close(ch) }, true
	}
	h.mu.Lock()
	limit := h.maxSubscribers
	if limit <= 0 {
		limit = maxWebUIEventSubscribers
	}
	if len(h.subscribers) >= limit {
		h.mu.Unlock()
		close(ch)
		return nil, nil, func() {}, false
	}
	replay := h.eventsAfterLocked(lastEventID)
	h.subscribers[ch] = struct{}{}
	h.mu.Unlock()

	return ch, replay, func() {
		h.mu.Lock()
		if _, ok := h.subscribers[ch]; ok {
			delete(h.subscribers, ch)
			close(ch)
		}
		h.mu.Unlock()
	}, true
}

func (h *webUIEventHub) eventsAfterLocked(lastEventID string) []appcore.ProbeEvent {
	taskID, seq, ok := decodeWebUIEventID(lastEventID)
	if !ok {
		return nil
	}
	replay := make([]appcore.ProbeEvent, 0)
	for _, event := range h.history[taskID] {
		if event.Seq > seq {
			replay = append(replay, event)
		}
	}
	return replay
}

func encodeWebUIEventID(event appcore.ProbeEvent) string {
	taskID := base64.RawURLEncoding.EncodeToString([]byte(strings.TrimSpace(event.TaskID)))
	return taskID + "." + strconv.Itoa(event.Seq)
}

func decodeWebUIEventID(raw string) (string, int, bool) {
	parts := strings.Split(strings.TrimSpace(raw), ".")
	if len(parts) != 2 || parts[0] == "" {
		return "", 0, false
	}
	taskID, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", 0, false
	}
	seq, err := strconv.Atoi(parts[1])
	if err != nil || seq < 0 {
		return "", 0, false
	}
	return string(taskID), seq, true
}
