package utils

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDownloadFileWithProgress(t *testing.T) {
	payload := bytes.Repeat([]byte("frp-panel-upgrade"), 2048)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	var calls atomic.Int64
	var lastDownloaded, lastTotal atomic.Int64
	fp, err := DownloadFileWithProgress(context.Background(), srv.URL+"/ok", "", func(downloaded, total int64) {
		calls.Add(1)
		lastDownloaded.Store(downloaded)
		lastTotal.Store(total)
	})
	require.NoError(t, err)
	defer os.Remove(fp)

	got, err := os.ReadFile(fp)
	require.NoError(t, err)
	require.Equal(t, payload, got)
	require.Greater(t, calls.Load(), int64(0))
	require.Equal(t, int64(len(payload)), lastDownloaded.Load())
	require.Equal(t, int64(len(payload)), lastTotal.Load())

	_, err = DownloadFileWithProgress(context.Background(), srv.URL+"/missing", "", nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "HTTP 404")
}
