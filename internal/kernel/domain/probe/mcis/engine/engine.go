package engine

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/mcis/bandit"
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
