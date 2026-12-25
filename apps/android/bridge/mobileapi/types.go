package mobileapi

import (
	"sync"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore"
)

type EventSink interface {
	OnProbeEvent(eventJSON string)
}

type Service struct {
	core *appcore.Service

	stateMu   sync.Mutex
	baseDir   string
	eventSink EventSink
}
