package bandit

import (
	"net/netip"
	"sync"
)

// SearchHead represents a single search head in multi-head search.
// Each head maintains its own sampler and focus area for diversity.
type SearchHead struct {
	ID      int
	Sampler *ThompsonSampler

	// Current focus area (the prefix this head is exploring)
	CurrentFocus netip.Prefix

	// History of explored prefixes (for diversity computation)
	History     []netip.Prefix
	historySize int

	mu sync.RWMutex
}

// NewSearchHead creates a new search head.
func NewSearchHead(id int, seed int64, timeoutMS float64, historySize int) *SearchHead {
	return &SearchHead{
		ID:          id,
		Sampler:     NewThompsonSampler(seed, timeoutMS),
		History:     make([]netip.Prefix, 0, historySize),
		historySize: historySize,
	}
}

// SetFocus updates the current focus prefix.
func (h *SearchHead) SetFocus(prefix netip.Prefix) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.CurrentFocus = prefix
	h.History = append(h.History, prefix)

	// Keep only recent history
	if len(h.History) > h.historySize {
		h.History = h.History[len(h.History)-h.historySize:]
	}
}

// GetFocus returns the current focus prefix.
func (h *SearchHead) GetFocus() netip.Prefix {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.CurrentFocus
}

// GetHistory returns a copy of the exploration history.
func (h *SearchHead) GetHistory() []netip.Prefix {
	h.mu.RLock()
	defer h.mu.RUnlock()
	result := make([]netip.Prefix, len(h.History))
	copy(result, h.History)
	return result
}

// HeadManager manages multiple search heads with diversity preservation.
type HeadManager struct {
	heads []*SearchHead
	mu    sync.RWMutex

	// Diversity parameters
	diversityWeight float64 // Weight for diversity penalty
	repulsionDecay  float64 // Decay factor for distance-based repulsion
}

// HeadManagerConfig holds configuration for the head manager.
type HeadManagerConfig struct {
	NumHeads        int
	TimeoutMS       float64
	BaseSeed        int64
	HistorySize     int
	DiversityWeight float64
	RepulsionDecay  float64
}

// DefaultHeadManagerConfig returns sensible defaults.
func DefaultHeadManagerConfig() HeadManagerConfig {
	return HeadManagerConfig{
		NumHeads:        4,
		TimeoutMS:       3000,
		BaseSeed:        0,
		HistorySize:     32,
		DiversityWeight: 0.3,
		RepulsionDecay:  0.5,
	}
}

// NewHeadManager creates a new head manager with the specified number of heads.
func NewHeadManager(cfg HeadManagerConfig) *HeadManager {
	heads := make([]*SearchHead, cfg.NumHeads)
	for i := 0; i < cfg.NumHeads; i++ {
		// Each head gets a different seed for independent sampling
		seed := cfg.BaseSeed + int64(i*9973)
		heads[i] = NewSearchHead(i, seed, cfg.TimeoutMS, cfg.HistorySize)
	}

	return &HeadManager{
		heads:           heads,
		diversityWeight: cfg.DiversityWeight,
		repulsionDecay:  cfg.RepulsionDecay,
	}
}

// NumHeads returns the number of search heads.
func (m *HeadManager) NumHeads() int {
	return len(m.heads)
}

// GetHead returns the head at the given index.
func (m *HeadManager) GetHead(idx int) *SearchHead {
	if idx < 0 || idx >= len(m.heads) {
		return nil
	}
	return m.heads[idx]
}
