package kubreplacer

import (
	"context"
	"log/slog"
	"time"

	"k8s.io/apimachinery/pkg/types"
)

type Replacer struct {
	cluster  Cluster
	ns       string
	interval time.Duration
	grace    time.Duration
	cooldown time.Duration

	brokenSince map[types.UID]time.Time
	skipUntil   map[types.UID]time.Time
}

type Option func(*Replacer)

func WithNamespace(ns string) Option   { return func(r *Replacer) { r.ns = ns } }
func WithGrace(d time.Duration) Option { return func(r *Replacer) { r.grace = d } }

func NewReplacer(c Cluster, opts ...Option) *Replacer {
	r := &Replacer{
		cluster:     c,
		interval:    15 * time.Second,
		grace:       2 * time.Minute,
		cooldown:    10 * time.Minute,
		brokenSince: map[types.UID]time.Time{},
		skipUntil:   map[types.UID]time.Time{},
	}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

func (r *Replacer) Run(ctx context.Context) error {
	t := time.NewTicker(r.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
			if err := r.reconcile(ctx, time.Now()); err != nil {
				// failed sweep != fatal , next tick retries
				slog.Error("reconcile", "err", err)
			}
		}
	}
}

func (r *Replacer) reconcile(ctx context.Context, now time.Time) error {
	deps, err := r.cluster.Deployments(ctx, r.ns)
	if err != nil {
		return err
	}
	for _, d := range deps {
		if err := r.check(ctx, d, now); err != nil {
			slog.Error("check", "deployment", d.Name, "err", err)
		}
	}
	return nil
}

func (r *Replacer) check(ctx context.Context, d Deployment, now time.Time) error {
	if until, ok := r.skipUntil[d.UID]; ok && now.Before(until) {
		return nil
	}
	revs, err := r.cluster.Revisions(ctx, d)
	if err != nil {
		return err
	}
	if len(revs) < 2 {
		return nil
	}
	current, previous := revs[0], revs[1]

	h, err := r.cluster.Health(ctx, d, current)
	if err != nil {
		return err
	}
	if !h.Broken {
		delete(r.brokenSince, d.UID)
		return nil
	}

	first, seen := r.brokenSince[d.UID]
	if !seen {
		r.brokenSince[d.UID] = now
		return nil
	}
	if now.Sub(first) < r.grace {
		return nil
	}

	if err := r.cluster.Rollback(ctx, d, previous); err != nil {
		return err
	}
	delete(r.brokenSince, d.UID)
	r.skipUntil[d.UID] = now.Add(r.cooldown)
	return nil
}
