package engine

import (
	"net/netip"
	"slices"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/mcis/bandit"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/mcis/cidr"
)

// trySplit attempts to split promising prefixes.
// It prioritizes nodes with good performance (low latency, high success rate).
func (e *Engine) trySplit() {
	// Get more candidates - be more aggressive about splitting
	candidates := e.tree.GetSplitCandidates(e.cfg.Heads * 4)

	splitCount := 0
	maxSplits := e.cfg.Heads * 2

	for _, node := range candidates {
		if splitCount >= maxSplits {
			break
		}
		if e.tree.SplitNode(node) != nil {
			splitCount++
		}
	}

	// Periodically rebalance heads to explore new areas
	e.headManager.RebalanceHeads(e.tree)
}

// getExploitationPrefixes returns prefixes that deserve intensive exploitation.
// These are prefixes containing top-performing IPs that we should sample more from.
// Returns prefixes sorted by best score (best first), with repeats for weighting.
func (e *Engine) getExploitationPrefixes() []netip.Prefix {
	topResults := e.topN.Snapshot()
	if len(topResults) == 0 {
		return nil
	}

	// Calculate thresholds
	bestScore := topResults[0].ScoreMS
	tier1Threshold := bestScore * 1.2 // Within 20% of best
	tier2Threshold := bestScore * 1.5 // Within 50% of best

	// Track best score per prefix
	prefixBestScore := make(map[netip.Prefix]float64)
	for _, r := range topResults {
		if r.ScoreMS > tier2Threshold {
			break
		}
		if _, exists := prefixBestScore[r.Prefix]; !exists {
			prefixBestScore[r.Prefix] = r.ScoreMS
		}
	}

	type rankedPrefix struct {
		prefix netip.Prefix
		score  float64
	}
	ranked := make([]rankedPrefix, 0, len(prefixBestScore))
	for prefix, score := range prefixBestScore {
		ranked = append(ranked, rankedPrefix{prefix: prefix, score: score})
	}
	slices.SortFunc(ranked, func(a, b rankedPrefix) int {
		if a.score < b.score {
			return -1
		}
		if a.score > b.score {
			return 1
		}
		if order := a.prefix.Addr().Compare(b.prefix.Addr()); order != 0 {
			return order
		}
		if a.prefix.Bits() < b.prefix.Bits() {
			return -1
		}
		if a.prefix.Bits() > b.prefix.Bits() {
			return 1
		}
		return 0
	})

	// Build weighted list: tier1 prefixes appear 3x, tier2 appear 1x.
	exploitPrefixes := make([]netip.Prefix, 0, len(ranked)*3)
	for _, item := range ranked {
		if item.score <= tier1Threshold {
			exploitPrefixes = append(exploitPrefixes, item.prefix, item.prefix, item.prefix)
		} else {
			exploitPrefixes = append(exploitPrefixes, item.prefix)
		}
	}

	return exploitPrefixes
}

// sampleIPWithDedup samples an IP with deduplication.
func (e *Engine) sampleIPWithDedup(prefix netip.Prefix, head *bandit.SearchHead) netip.Addr {
	prefix = prefix.Masked()

	// Check if prefix has any host bits
	hostBits := 32 - prefix.Bits()
	if prefix.Addr().Is6() {
		hostBits = 128 - prefix.Bits()
	}

	if hostBits <= 0 {
		return prefix.Addr()
	}

	const maxTries = 32
	var last netip.Addr

	for i := 0; i < maxTries; i++ {
		ip := head.Sampler.SampleIP(prefix)
		last = ip

		// Use uint128 representation for efficient dedup
		key := ipToKey(ip)
		if _, loaded := e.seenIPs.LoadOrStore(key, struct{}{}); !loaded {
			return ip
		}
	}

	// Too many duplicates, return last sampled
	return last
}

// ipToKey deduplicates IPv6 candidates by their standard /64 boundary.
func ipToKey(ip netip.Addr) netip.Prefix {
	return resultNetworkKey(ip)
}

// loadPrefixes loads and deduplicates CIDR prefixes from the request.
func loadPrefixes(req Request) ([]netip.Prefix, error) {
	var pfxs []netip.Prefix

	if len(req.CIDRs) > 0 {
		ps, err := cidr.ParseCIDRs(req.CIDRs)
		if err != nil {
			return nil, err
		}
		pfxs = append(pfxs, ps...)
	}

	if req.CIDRFile != "" {
		ps, err := cidr.ReadCIDRsFromFile(req.CIDRFile)
		if err != nil {
			return nil, err
		}
		pfxs = append(pfxs, ps...)
	}

	// Deduplicate
	seen := make(map[netip.Prefix]struct{}, len(pfxs))
	unique := make([]netip.Prefix, 0, len(pfxs))
	for _, p := range pfxs {
		p = p.Masked()
		if _, exists := seen[p]; !exists {
			seen[p] = struct{}{}
			unique = append(unique, p)
		}
	}

	return unique, nil
}
