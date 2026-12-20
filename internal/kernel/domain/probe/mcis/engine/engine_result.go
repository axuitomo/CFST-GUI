package engine

import (
	"context"
	"fmt"
	"net/netip"
	"sync"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/mcis/bandit"
	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/mcis/probe"
)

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
