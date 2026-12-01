package cmd

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"certificate.stream/service/certificate/v1"
)

type blockingSink struct {
	started chan struct{}
	release chan struct{}
	active  atomic.Int32
	max     atomic.Int32
	written atomic.Int32
}

func (s *blockingSink) Init(context.Context) error { return nil }
func (s *blockingSink) String() string             { return "test" }
func (s *blockingSink) Put(ctx context.Context, batch *certificate.Batch) error {
	active := s.active.Add(1)
	for {
		max := s.max.Load()
		if active <= max || s.max.CompareAndSwap(max, active) {
			break
		}
	}
	s.started <- struct{}{}
	select {
	case <-s.release:
	case <-ctx.Done():
		return ctx.Err()
	}
	s.written.Add(1)
	s.active.Add(-1)
	return nil
}

func TestWriteBatchesBoundsConcurrencyAndDrains(t *testing.T) {
	const workers, total = 2, 8
	s := &blockingSink{started: make(chan struct{}, total), release: make(chan struct{})}
	batches := make(chan *certificate.Batch, total)
	for i := 0; i < total; i++ {
		batches <- &certificate.Batch{}
	}
	close(batches)
	done := make(chan struct{})
	go func() {
		writeBatches(s, batches, workers)
		close(done)
	}()
	for i := 0; i < workers; i++ {
		select {
		case <-s.started:
		case <-time.After(time.Second):
			t.Fatal("sink workers did not start")
		}
	}
	select {
	case <-done:
		t.Fatal("returned before sink writes completed")
	default:
	}
	close(s.release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("sink workers did not drain")
	}
	if s.max.Load() > workers || s.written.Load() != total {
		t.Fatalf("max concurrency %d, written %d; want at most %d and %d", s.max.Load(), s.written.Load(), workers, total)
	}
}
