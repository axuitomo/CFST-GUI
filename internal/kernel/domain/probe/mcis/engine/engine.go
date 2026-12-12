package engine

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/mcis/bandit"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/mcis/cidr"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/mcis/probe"
)

// Engine is the core search engine using hierarchical Thompson Sampling.
type Engine struct {
	cfg      Config
	probeCfg probe.Config

	tree        *bandit.ArmTree
	headManager *bandit.HeadManager
	topN        *TopNCollector

	// Worker coordination
	tasks chan probeTask
	done  chan probeDone

	// Statistics
	submitted atomic.Int64
	completed atomic.Int64

	// Deduplication using atomic map
	seenIPs sync.Map
}

type probeTask struct {
	headID int
	prefix netip.Prefix
	ip     netip.Addr
}

type probeDone struct {
	task   probeTask
	result probe.Result
}

// New creates a new search engine.
func New(cfg Config, probeCfg probe.Config) *Engine {
	cfg.ApplyDefaults()
	return &Engine{
		cfg:      cfg,
		probeCfg: probeCfg,
	}
}

// Run executes the search with the given CIDRs.
func (e *Engine) Run(ctx context.Context, req Request) (Response, error) {
	if err := e.cfg.Validate(); err != nil {
		return Response{}, err
	}

	// Load prefixes
	prefixes, err := loadPrefixes(req)
	if err != nil {
		return Response{}, err
	}
	if len(prefixes) == 0 {
		return Response{}, errors.New("no CIDR provided (use --cidr or --cidr-file)")
	}
	if len(prefixes) > e.cfg.MaxTreeNodes {
		return Response{}, fmt.Errorf("CIDR root count %d exceeds max tree nodes %d", len(prefixes), e.cfg.MaxTreeNodes)
	}

	e.submitted.Store(0)
	e.completed.Store(0)
	e.seenIPs = sync.Map{}

	seed := e.cfg.Seed
	if seed == 0 {
		seed = time.Now().UnixNano()
	}

	// Initialize components
	timeoutMS := req.TimeoutMS()
	e.tree = bandit.NewArmTree(prefixes, e.cfg.ToTreeConfig())
	headCfg := e.cfg.ToHeadManagerConfig(timeoutMS)
	headCfg.BaseSeed = seed
	e.headManager = bandit.NewHeadManager(headCfg)
	e.topN = NewTopNCollector(e.cfg.TopN)

	// Initialize channels
	e.tasks = make(chan probeTask, e.cfg.Concurrency*2)
	e.done = make(chan probeDone, e.cfg.Concurrency*2)

	// Start workers
	var wg sync.WaitGroup
	for i := 0; i < e.cfg.Concurrency; i++ {
		wg.Add(1)
		go e.worker(ctx, &wg, req.Probe)
	}

	// Run main event-driven scheduling loop
	err = e.schedule(ctx, timeoutMS)

	// Cleanup
	close(e.tasks)
	wg.Wait()
	close(e.done)

	// Drain any remaining results
	for d := range e.done {
		e.processOneResult(d, timeoutMS)
	}

	timedOut := errors.Is(err, context.DeadlineExceeded)
	if err != nil && !errors.Is(err, context.Canceled) && !timedOut {
		return Response{}, err
	}

	return Response{
		Top:       e.topN.Snapshot(),
		Completed: int(e.completed.Load()),
		Budget:    e.cfg.Budget,
		TimedOut:  timedOut,
	}, nil
}

func (e *Engine) waitIfPaused() {
	if e != nil && e.cfg.WaitPaused != nil {
		e.cfg.WaitPaused()
	}
}

// schedule is the main event-driven scheduling loop.
func (e *Engine) schedule(ctx context.Context, timeoutMS float64) error {
	start := time.Now()
	lastLog := time.Now()
	lastSplit := int64(0)
	succeeded := 0
	failed := 0

	// Initial fill - submit initial batch of tasks
	initialBatch := e.cfg.Concurrency * 2
	if initialBatch > e.cfg.Budget {
		initialBatch = e.cfg.Budget
	}

	for i := 0; i < initialBatch; i++ {
		e.waitIfPaused()
		if err := ctx.Err(); err != nil {
			return err
		}
		headID := i % e.cfg.Heads
		if err := e.submitOneTask(ctx, headID); err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return err
			}
		}
	}

	// Main event loop - process results and submit new tasks
	for e.completed.Load() < int64(e.cfg.Budget) {
		select {
		case <-ctx.Done():
			return ctx.Err()

		case d := <-e.done:
			// Process the completed probe
			e.processOneResult(d, timeoutMS)
			completed := e.completed.Add(1)
			if d.result.OK {
				succeeded++
			} else {
				failed++
			}
			if e.cfg.OnProgress != nil {
				colo := ""
				if d.result.Trace != nil {
					colo = d.result.Trace["colo"]
				}
				e.cfg.OnProgress(Progress{
					Candidates: e.topN.Len(), Completed: int(completed), Concurrency: e.cfg.Concurrency, Elapsed: time.Since(start),
					Failed: failed, LastColo: colo, LastIP: d.task.ip.String(), LastOK: d.result.OK,
					Succeeded: succeeded, Total: e.cfg.Budget,
				})
			}

			// Check if we need to split - more aggressive splitting
			if completed-lastSplit >= int64(e.cfg.SplitInterval) {
				e.trySplit()
				lastSplit = completed
			}

			// Submit replacement task if we haven't reached budget
			submitted := e.submitted.Load()
			if submitted < int64(e.cfg.Budget) {
				e.waitIfPaused()
				if err := ctx.Err(); err != nil {
					return err
				}
				headID := int(submitted) % e.cfg.Heads
				if err := e.submitOneTask(ctx, headID); err != nil {
					// Non-fatal: surface in verbose mode and continue.
					if e.cfg.Verbose {
						fmt.Fprintf(os.Stderr, "engine: submit task failed: %v\n", err)
					}
				}
			}

			// Verbose logging
			if e.cfg.Verbose && time.Since(lastLog) > time.Second {
				best := e.topN.Best()
				elapsed := time.Since(start).Truncate(100 * time.Millisecond)
				fmt.Fprintf(os.Stderr, "progress: %d/%d done, best=%.1fms ip=%s prefix=%s elapsed=%s nodes=%d\n",
					completed, e.cfg.Budget, best.ScoreMS, best.IP.String(), best.Prefix.String(), elapsed, e.tree.Size())
				lastLog = time.Now()
			}
		}
	}

	return nil
}

// submitOneTask submits a single probe task for a head.
func (e *Engine) submitOneTask(ctx context.Context, headID int) error {
	head := e.headManager.GetHead(headID % e.cfg.Heads)
	if head == nil {
		return nil
	}

	var prefix netip.Prefix

	// Exploitation mode: directly sample from known-good prefixes
	// This ensures we find multiple IPs from the best regions
	completed := e.completed.Load()
	budget := int64(e.cfg.Budget)

	// Gradually increase exploitation rate as we progress
	// Early: 20% exploit, Late: 50% exploit
	exploitRate := 0.2 + 0.3*float64(completed)/float64(budget)
	if exploitRate > 0.5 {
		exploitRate = 0.5
	}

	if completed > 30 { // Only after initial exploration
		exploitPrefixes := e.getExploitationPrefixes()
		if len(exploitPrefixes) > 0 && head.Sampler != nil {
			if r := head.Sampler.SampleUniform(); r < exploitRate {
				// Pick a random prefix from exploit list, weighted toward better ones
				idx := int(r / exploitRate * float64(len(exploitPrefixes)))
				if idx >= len(exploitPrefixes) {
					idx = len(exploitPrefixes) - 1
				}
				prefix = exploitPrefixes[idx]
			}
		}
	}

	// If not exploiting, use Thompson Sampling with diversity
	if !prefix.IsValid() {
		prefix = e.headManager.SelectNextPrefix(head, e.tree, e.cfg.Beam)
	}

	if !prefix.IsValid() {
		// Fallback to any leaf
		leaves := e.tree.LeafNodes()
		if len(leaves) > 0 {
			prefix = leaves[headID%len(leaves)].Prefix
		}
	}

	if !prefix.IsValid() {
		return nil
	}

	ip := e.sampleIPWithDedup(prefix, head)

	select {
	case e.tasks <- probeTask{headID: headID, prefix: prefix, ip: ip}:
		e.submitted.Add(1)
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// passColoFilter returns true if the result with the given colo should enter TopN.
// Empty colo is treated as "no colo". When both ColoAllow and ColoBlock are empty, all pass.
func (e *Engine) passColoFilter(colo string) bool {
	colo = normalizeColoCode(colo)
	if len(e.cfg.ColoAllow) > 0 {
		for _, configured := range e.cfg.ColoAllow {
			if normalized := normalizeColoCode(configured); normalized != "" && normalized == colo {
				return true
			}
		}
		return false
	}
	if len(e.cfg.ColoBlock) > 0 {
		for _, configured := range e.cfg.ColoBlock {
			if normalized := normalizeColoCode(configured); normalized != "" && normalized == colo {
				return false
			}
		}
		return true
	}
	return true
}

func normalizeColoCode(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	if len(value) != 3 {
		return ""
	}
	for _, r := range value {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return ""
		}
	}
	return value
}

// processOneResult processes a single probe result.
func (e *Engine) processOneResult(d probeDone, timeoutMS float64) {
	// Update arm tree with result
	e.tree.Update(d.task.prefix, d.result.OK, float64(d.result.TotalMS), timeoutMS)
	if !d.result.OK {
		return
	}

	// Get arm stats
	node := e.tree.GetNode(d.task.prefix)
	var stats bandit.ArmStats
	if node != nil {
		stats = node.Stats()
	}

	// Colo filter: only consider for TopN if colo passes
	colo := ""
	if d.result.Trace != nil {
		colo = d.result.Trace["colo"]
	}
	if !e.passColoFilter(colo) {
		return
	}

	// Successful probes use their measured total latency as the TopN score.
	score := float64(d.result.TotalMS)

	// Add to top N
	e.topN.Consider(TopResult{
		IP:            d.task.ip,
		Prefix:        d.task.prefix,
		OK:            d.result.OK,
		Status:        d.result.Status,
		Error:         d.result.Error,
		ConnectMS:     d.result.ConnectMS,
		TLSMS:         d.result.TLSMS,
		TTFBMS:        d.result.TTFBMS,
		TotalMS:       d.result.TotalMS,
		ScoreMS:       score,
		Trace:         d.result.Trace,
		ProbeRounds:   d.result.Rounds,
		PrefixSamples: stats.Samples,
		PrefixOK:      stats.Successes,
		PrefixFail:    stats.Failures,
	})
}

// worker runs probe tasks.
func (e *Engine) worker(ctx context.Context, wg *sync.WaitGroup, probeCfg probe.Config) {
	defer wg.Done()

	prober := probe.NewProber(probeCfg)

	defer prober.Close()
	// Calculate timeout for multiple rounds
	rounds := probeCfg.Rounds
	if rounds <= 0 {
		rounds = 6
	}
	multiTimeout := probeCfg.Timeout * time.Duration(rounds)

	for task := range e.tasks {
		e.waitIfPaused()
		if ctx.Err() != nil {
			return
		}
		result := probeTaskSafe(ctx, prober, multiTimeout, task.ip)

		select {
		case e.done <- probeDone{task: task, result: result}:
		case <-ctx.Done():
			return
		}
	}
}

func probeTaskSafe(ctx context.Context, prober *probe.Prober, multiTimeout time.Duration, ip netip.Addr) (result probe.Result) {
	pctx, cancel := context.WithTimeout(ctx, multiTimeout)
	defer cancel()
	defer func() {
		if recovered := recover(); recovered != nil {
			result = probe.Result{
				IP:    ip,
				OK:    false,
				Error: fmt.Sprintf("worker_panic: %v", recovered),
			}
		}
	}()
	return prober.ProbeHTTPTraceMulti(pctx, ip)
}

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
