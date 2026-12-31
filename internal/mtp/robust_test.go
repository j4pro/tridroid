package mtp_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/tridroid/tridroid/internal/mtp"
	"github.com/tridroid/tridroid/internal/mtp/mtptest"
)

// wrapped delegates to a fake phone but can hang reads or slip in a stale container.
type wrapped struct {
	*mtptest.Device
	mu    sync.Mutex
	hang  bool
	stale []byte
}

func (w *wrapped) Read(ctx context.Context, p []byte) (int, error) {
	w.mu.Lock()
	hang, stale := w.hang, w.stale
	w.stale = nil
	w.mu.Unlock()
	if hang {
		<-ctx.Done() // a wedged phone: nothing ever arrives
		return 0, ctx.Err()
	}
	if stale != nil {
		return copy(p, stale), nil
	}
	return w.Device.Read(ctx, p)
}

func TestSession_HungPhoneTimesOutInsteadOfBlockingForever(t *testing.T) {
	w := &wrapped{Device: newFake(mtptest.Options{})}
	s, err := mtp.OpenSession(context.Background(), w)
	if err != nil {
		t.Fatal(err)
	}
	s.SetIOTimeout(50 * time.Millisecond)
	w.mu.Lock()
	w.hang = true
	w.mu.Unlock()
	done := make(chan error, 1)
	go func() { _, err := s.StorageIDs(context.Background()); done <- err }()
	select {
	case err := <-done:
		if !errors.Is(err, mtp.ErrDisconnected) {
			t.Fatalf("err = %v, want ErrDisconnected", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("transaction blocked forever on a hung phone")
	}
}

func TestSession_IgnoresResponseFromAnotherTransaction(t *testing.T) {
	w := &wrapped{Device: newFake(mtptest.Options{})}
	s, err := mtp.OpenSession(context.Background(), w)
	if err != nil {
		t.Fatal(err)
	}
	// A leftover "OK" for an old transaction must not be taken as the answer to GetStorageIDs.
	w.mu.Lock()
	w.stale = mtp.EncodeContainer(mtp.ContainerResponse, uint16(mtp.RespOK), 999)
	w.mu.Unlock()
	ids, err := s.StorageIDs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != sid {
		t.Fatalf("ids = %v (stale response accepted?)", ids)
	}
}
