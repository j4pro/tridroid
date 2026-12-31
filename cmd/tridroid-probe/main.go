// Command tridroid-probe exercises a real phone over USB MTP: listing devices and measuring throughput.
package main

import (
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"github.com/tridroid/tridroid/internal/phonefs"
	"io"
	"os"
	"time"

	"github.com/tridroid/tridroid/internal/mtp"
	"github.com/tridroid/tridroid/internal/usbmtp"
)

func main() {
	size := flag.Int("mb", 256, "bench file size in MiB")
	chunk := flag.Int("chunk", 32, "chunk size in MiB")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: tridroid-probe [flags] list | ls [path] | bench")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() < 1 {
		flag.Usage()
		os.Exit(2)
	}
	e, err := usbmtp.NewEnumerator()
	check(err)
	defer e.Close()
	cands, err := e.Scan()
	check(err)
	switch flag.Arg(0) {
	case "list":
		if len(cands) == 0 {
			fmt.Println("no Android devices found")
		}
		for _, c := range cands {
			fmt.Printf("%s  %04x:%04x  %s %s  serial=%s  mtp=%v  speed=%s\n", c.Key, c.VID, c.PID, c.Manufacturer, c.Product, c.Serial, c.HasMTP, c.Speed)
		}
	case "ls":
		s := openFirst(e, cands)
		defer s.Close()
		dir := "/"
		if flag.NArg() > 1 {
			dir = flag.Arg(1)
		}
		ls(s, dir)
	case "bench":
		s := openFirst(e, cands)
		defer s.Close()
		bench(s, int64(*size)<<20, int64(*chunk)<<20)
	default:
		flag.Usage()
		os.Exit(2)
	}
}

func openFirst(e *usbmtp.Enumerator, cands []usbmtp.Candidate) *mtp.Session {
	for _, c := range cands {
		if !c.HasMTP {
			continue
		}
		t, err := e.Open(c)
		check(err)
		s, err := mtp.OpenSession(context.Background(), t)
		check(err)
		fmt.Printf("opened %s %s (speed %s, edit=%v, proplist=%v)\n", s.Info().Manufacturer, s.Info().Model, c.Speed,
			s.Supports(mtp.OpBeginEditObject), s.Supports(mtp.OpGetObjectPropList))
		return s
	}
	fmt.Fprintln(os.Stderr, "no phone in File transfer mode found")
	os.Exit(1)
	return nil
}

func bench(s *mtp.Session, size, chunk int64) {
	ctx := context.Background()
	ids, err := s.StorageIDs(ctx)
	check(err)
	if len(ids) == 0 {
		fmt.Fprintln(os.Stderr, "phone is locked: unlock it and retry")
		os.Exit(1)
	}
	sid := ids[0]
	src := io.LimitReader(rand.Reader, size)
	start := time.Now()
	h, err := s.SendObjectInfo(ctx, sid, mtp.ParentRoot, mtp.ObjectInfo{Format: mtp.FormatUndefined, Filename: "tridroid-bench.bin", Modified: time.Now()}, uint64(size))
	check(err)
	check(s.SendObject(ctx, src, size))
	report("push (SendObject)", size, time.Since(start))

	start = time.Now()
	var got int64
	for got < size {
		n, err := s.ReadPartial(ctx, h, uint64(got), uint32(min(chunk, size-got)), io.Discard)
		check(err)
		if n == 0 {
			break
		}
		got += n
	}
	report(fmt.Sprintf("pull (GetPartialObject64, %d MiB chunks)", chunk>>20), got, time.Since(start))

	if s.Supports(mtp.OpBeginEditObject) {
		h2, err := s.SendObjectInfo(ctx, sid, mtp.ParentRoot, mtp.ObjectInfo{Format: mtp.FormatUndefined, Filename: "tridroid-bench-edit.bin", Modified: time.Now()}, 0)
		check(err)
		check(s.SendObject(ctx, io.LimitReader(rand.Reader, 0), 0))
		start = time.Now()
		check(s.BeginEdit(ctx, h2))
		var off int64
		for off < size {
			n := min(chunk, size-off)
			check(s.SendPartial(ctx, h2, uint64(off), io.LimitReader(rand.Reader, n), uint32(n)))
			off += n
		}
		check(s.EndEdit(ctx, h2))
		report(fmt.Sprintf("push (edit mode, %d MiB chunks)", chunk>>20), size, time.Since(start))
		_ = s.Delete(ctx, h2)
	}
	_ = s.Delete(ctx, h)
}

func report(what string, n int64, d time.Duration) {
	fmt.Printf("%-45s %7.1f MB/s  (%d MiB in %s)\n", what, float64(n)/d.Seconds()/1e6, n>>20, d.Round(time.Millisecond))
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// ls prints a folder as TriDroid sees it, plus the raw prop-list and handle counts for comparison.
func ls(s *mtp.Session, dir string) {
	ctx := context.Background()
	ids, err := s.StorageIDs(ctx)
	check(err)
	if len(ids) == 0 {
		fmt.Println("no storages (is the phone unlocked?)")
		return
	}
	fs := phonefs.New(s)
	d, err := fs.Stat(ctx, ids[0], dir)
	check(err)
	t0 := time.Now()
	es, err := fs.List(ctx, ids[0], dir)
	check(err)
	took := time.Since(t0)
	for _, e := range es {
		kind := "file"
		if e.IsDir {
			kind = "dir "
		}
		fmt.Printf("%s  %12d  %s  %s\n", kind, e.Size, e.Modified.Format("2006-01-02 15:04"), e.Name)
	}
	fmt.Printf("%d entries via phonefs in %v\n", len(es), took.Round(time.Millisecond))
	if d.Handle != mtp.ParentRoot && s.Supports(mtp.OpGetObjectPropList) {
		props, err := s.PropList(ctx, d.Handle)
		if err != nil {
			fmt.Printf("raw all-properties prop list refused: %v (phonefs asks per property)\n", err)
		} else {
			raw := map[uint32]bool{}
			for _, p := range props {
				raw[p.Handle] = true
			}
			fmt.Printf("raw prop list: %d objects, includes the folder itself: %v\n", len(raw), raw[d.Handle])
		}
	}
	hs, err := s.ObjectHandles(ctx, ids[0], d.Handle)
	check(err)
	fmt.Printf("raw object handles: %d\n", len(hs))
}
