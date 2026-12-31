package main

import (
	"context"
	"net/http"
	"strconv"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/tridroid/tridroid/internal/app"
	"github.com/tridroid/tridroid/internal/device"
	"github.com/tridroid/tridroid/internal/phonefs"
	"github.com/tridroid/tridroid/internal/thumbs"
)

// thumbnailMiddleware serves GET /thumb?d=<device>&s=<storage>&p=<path> from the phone's MTP thumbnails.
func thumbnailMiddleware(core *app.Core, mgr *device.Manager) application.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/thumb" {
				next.ServeHTTP(w, r)
				return
			}
			q := r.URL.Query()
			dev, p := q.Get("d"), q.Get("p")
			st, _ := strconv.ParseUint(q.Get("s"), 10, 32)
			key := thumbs.Key(dev, uint32(st), p)
			data, ok := core.Thumbs.Get(key)
			if !ok {
				data = fetchThumb(r.Context(), mgr, dev, uint32(st), p)
				core.Thumbs.Put(key, data)
			}
			if len(data) == 0 {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", http.DetectContentType(data))
			w.Header().Set("Cache-Control", "max-age=3600")
			_, _ = w.Write(data)
		})
	}
}

func fetchThumb(ctx context.Context, mgr *device.Manager, dev string, storage uint32, p string) []byte {
	fs, ok := mgr.FS(dev)
	if !ok {
		return nil
	}
	e, err := fs.Stat(ctx, storage, p)
	if err != nil || (e.Category != phonefs.CatImage && e.Category != phonefs.CatVideo) {
		return nil
	}
	data, err := fs.Session().Thumb(ctx, e.Handle)
	if err != nil {
		return nil
	}
	return data
}
