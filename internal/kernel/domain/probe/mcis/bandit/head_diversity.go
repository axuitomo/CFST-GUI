package bandit

import (
	"math"
	"net/netip"
)

// getOtherHeadFocuses returns the current focus of all other heads.
func (m *HeadManager) getOtherHeadFocuses(excludeID int) []netip.Prefix {
	m.mu.RLock()
	defer m.mu.RUnlock()

	focuses := make([]netip.Prefix, 0, len(m.heads)-1)
	for _, head := range m.heads {
		if head.ID != excludeID {
			focus := head.GetFocus()
			if focus.IsValid() {
				focuses = append(focuses, focus)
			}
		}
	}
	return focuses
}

// computeDiversityPenalty computes a penalty based on proximity to other heads.
// Higher penalty = closer to other heads = should be avoided.
func (m *HeadManager) computeDiversityPenalty(prefix netip.Prefix, otherFocuses []netip.Prefix) float64 {
	if len(otherFocuses) == 0 {
		return 0
	}

	var totalPenalty float64
	for _, other := range otherFocuses {
		distance := prefixDistance(prefix, other)
		if distance == 0 {
			// Same prefix: maximum penalty
			totalPenalty += 1.0
		} else {
			// Inverse distance with decay
			totalPenalty += math.Pow(m.repulsionDecay, float64(distance))
		}
	}

	return totalPenalty / float64(len(otherFocuses))
}

// prefixDistance computes a distance metric between two prefixes.
// 0 = identical, larger = more different.
func prefixDistance(a, b netip.Prefix) int {
	// Different address families: maximum distance
	if a.Addr().Is4() != b.Addr().Is4() {
		return 128
	}

	// Find the common prefix length
	aBits := a.Bits()
	bBits := b.Bits()
	minBits := aBits
	if bBits < minBits {
		minBits = bBits
	}

	// Compare the network portions
	if a.Addr().Is4() {
		aBytes := a.Addr().As4()
		bBytes := b.Addr().As4()
		return compareBytes(aBytes[:], bBytes[:], minBits)
	}

	aBytes := a.Addr().As16()
	bBytes := b.Addr().As16()
	return compareBytes(aBytes[:], bBytes[:], minBits)
}

// compareBytes returns the number of matching prefix bits.
func compareBytes(a, b []byte, maxBits int) int {
	matching := 0
	for i := 0; i < len(a) && matching < maxBits; i++ {
		xor := a[i] ^ b[i]
		if xor == 0 {
			matching += 8
			if matching > maxBits {
				matching = maxBits
			}
		} else {
			// Count leading zeros in XOR
			for bit := 7; bit >= 0 && matching < maxBits; bit-- {
				if (xor>>uint(bit))&1 == 0 {
					matching++
				} else {
					break
				}
			}
			break
		}
	}

	// Distance = maxBits - matching
	return maxBits - matching
}

// RebalanceHeads reassigns heads to different areas if they've converged.
func (m *HeadManager) RebalanceHeads(tree *ArmTree) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Check if heads have converged (all exploring similar areas)
	focuses := make([]netip.Prefix, 0, len(m.heads))
	for _, head := range m.heads {
		focus := head.GetFocus()
		if focus.IsValid() {
			focuses = append(focuses, focus)
		}
	}

	if len(focuses) < 2 {
		return
	}

	// Compute pairwise distances
	var totalDistance int
	pairs := 0
	for i := 0; i < len(focuses); i++ {
		for j := i + 1; j < len(focuses); j++ {
			totalDistance += prefixDistance(focuses[i], focuses[j])
			pairs++
		}
	}

	if pairs == 0 {
		return
	}

	avgDistance := float64(totalDistance) / float64(pairs)

	// If average distance is too low, force rebalancing
	// Threshold: less than 4 bits of difference on average
	if avgDistance < 4 {
		leaves := tree.LeafNodes()
		if len(leaves) < len(m.heads) {
			return
		}

		// Assign each head to a different part of the search space
		for i, head := range m.heads {
			idx := (i * len(leaves)) / len(m.heads)
			head.SetFocus(leaves[idx].Prefix)
		}
	}
}
