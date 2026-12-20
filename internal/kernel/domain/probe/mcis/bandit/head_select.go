package bandit

import (
	"net/netip"
)

// SelectNextPrefix selects the next prefix for a head to explore,
// considering both Thompson Sampling scores and diversity penalties.
// It also gives a bonus to finer prefixes (children of good parents).
func (m *HeadManager) SelectNextPrefix(head *SearchHead, tree *ArmTree, beamWidth int) netip.Prefix {
	candidates := tree.LeafNodes()
	if len(candidates) == 0 {
		return netip.Prefix{}
	}

	// Get what other heads are currently exploring
	otherFocuses := m.getOtherHeadFocuses(head.ID)

	// Score each candidate with diversity penalty
	type scoredCandidate struct {
		node     *ArmNode
		combined float64
	}

	scored := make([]scoredCandidate, len(candidates))
	for i, node := range candidates {
		// Thompson Sampling score (lower is better)
		tsScore := head.Sampler.SampleScore(node)

		// Diversity penalty (repulsion from other heads)
		penalty := m.computeDiversityPenalty(node.Prefix, otherFocuses)

		// Depth bonus: prefer drilling into finer prefixes
		// This encourages exploitation of promising sub-regions
		depthBonus := 0.0
		bits := node.Prefix.Bits()
		if node.Prefix.Addr().Is4() {
			// For IPv4: /24 is max, /16 is starting point
			// Give up to 20% bonus for finer prefixes
			depthBonus = float64(bits-16) / 8.0 * 0.2
		} else {
			// For IPv6: /56 is max, /32 is typical starting point
			depthBonus = float64(bits-32) / 24.0 * 0.2
		}
		if depthBonus < 0 {
			depthBonus = 0
		}

		// Combined score (lower is better)
		// Apply diversity penalty and depth bonus
		combined := tsScore * (1 + m.diversityWeight*penalty) * (1 - depthBonus)

		scored[i] = scoredCandidate{
			node:     node,
			combined: combined,
		}
	}

	// Find the best candidate
	best := scored[0]
	for _, s := range scored[1:] {
		if s.combined < best.combined {
			best = s
		}
	}

	// Update head's focus
	head.SetFocus(best.node.Prefix)

	return best.node.Prefix
}

// SelectBeam selects a beam of prefixes for a head to explore.
func (m *HeadManager) SelectBeam(head *SearchHead, tree *ArmTree, beamWidth int) []netip.Prefix {
	candidates := tree.LeafNodes()
	if len(candidates) == 0 {
		return nil
	}

	otherFocuses := m.getOtherHeadFocuses(head.ID)

	// Score all candidates
	type scoredCandidate struct {
		prefix   netip.Prefix
		combined float64
	}

	scored := make([]scoredCandidate, len(candidates))
	for i, node := range candidates {
		tsScore := head.Sampler.SampleScore(node)
		penalty := m.computeDiversityPenalty(node.Prefix, otherFocuses)

		// Depth bonus: prefer drilling into finer prefixes
		// This encourages exploitation of promising sub-regions
		depthBonus := 0.0
		bits := node.Prefix.Bits()
		if node.Prefix.Addr().Is4() {
			// For IPv4: /24 is max, /16 is starting point
			// Give up to 20% bonus for finer prefixes
			depthBonus = float64(bits-16) / 8.0 * 0.2
		} else {
			// For IPv6: /56 is max, /32 is typical starting point
			depthBonus = float64(bits-32) / 24.0 * 0.2
		}
		if depthBonus < 0 {
			depthBonus = 0
		}

		// Combined score (lower is better)
		// Apply diversity penalty and depth bonus
		combined := tsScore * (1 + m.diversityWeight*penalty) * (1 - depthBonus)

		scored[i] = scoredCandidate{
			prefix:   node.Prefix,
			combined: combined,
		}
	}

	// Partial sort to get top beamWidth
	for i := 0; i < beamWidth && i < len(scored); i++ {
		minIdx := i
		for j := i + 1; j < len(scored); j++ {
			if scored[j].combined < scored[minIdx].combined {
				minIdx = j
			}
		}
		scored[i], scored[minIdx] = scored[minIdx], scored[i]
	}

	if beamWidth > len(scored) {
		beamWidth = len(scored)
	}

	result := make([]netip.Prefix, beamWidth)
	for i := 0; i < beamWidth; i++ {
		result[i] = scored[i].prefix
	}

	// Update focus to best
	if len(result) > 0 {
		head.SetFocus(result[0])
	}

	return result
}
