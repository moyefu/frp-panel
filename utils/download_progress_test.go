package utils

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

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

func TestDownloadFileAllowsSlowSteadyTransferBeyondIdleWindow(t *testing.T) {
	oldIdle := downloadIdleTimeout
	oldHeader := downloadResponseHeaderTimeout
	downloadIdleTimeout = 280 * time.Millisecond
	downloadResponseHeaderTimeout = 2 * time.Second
	defer func() {
		downloadIdleTimeout = oldIdle
		downloadResponseHeaderTimeout = oldHeader
	}()

	chunk := bytes.Repeat([]byte("A"), 4096)
	const chunkCount = 7
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		w.WriteHeader(http.StatusOK)
		for range chunkCount {
			_, _ = w.Write(chunk)
			if ok {
				flusher.Flush()
			}
			time.Sleep(80 * time.Millisecond)
		}
	}))
	defer srv.Close()

	fp, err := DownloadFileWithProgress(context.Background(), srv.URL+"/slow", "", nil)
	require.NoError(t, err)
	defer os.Remove(fp)

	got, err := os.ReadFile(fp)
	require.NoError(t, err)
	require.Len(t, got, len(chunk)*chunkCount)
}

func TestDownloadFileAbortsWhenStalled(t *testing.T) {
	oldIdle := downloadIdleTimeout
	oldHeader := downloadResponseHeaderTimeout
	downloadIdleTimeout = 200 * time.Millisecond
	downloadResponseHeaderTimeout = 2 * time.Second
	defer func() {
		downloadIdleTimeout = oldIdle
		downloadResponseHeaderTimeout = oldHeader
	}()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(bytes.Repeat([]byte("X"), 1024))
		if ok {
			flusher.Flush()
		}
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer srv.Close()

	start := time.Now()
	_, err := DownloadFileWithProgress(context.Background(), srv.URL+"/stall", "", nil)
	elapsed := time.Since(start)
	require.Error(t, err)
	require.Contains(t, err.Error(), "download stalled")
	require.Less(t, elapsed, 6*time.Second)
}

func TestDownloadFileRetriesWithFreshHTTP1Client(t *testing.T) {
	require.True(t, isRetryableDownloadErr(errors.New("http2: timeout awaiting response headers")))
	require.True(t, isRetryableDownloadErr(errors.New("stream error: stream ID 1; CANCEL")))

	oldHeader := downloadResponseHeaderTimeout
	downloadResponseHeaderTimeout = 300 * time.Millisecond
	defer func() {
		downloadResponseHeaderTimeout = oldHeader
	}()

	var hits atomic.Int32
	var retryProtoMajor atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if n == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		retryProtoMajor.Store(int32(r.ProtoMajor))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("recovered"))
	}))
	defer srv.Close()

	fp, err := DownloadFileWithProgress(context.Background(), srv.URL+"/retry", "", nil)
	require.NoError(t, err)
	defer os.Remove(fp)

	got, err := os.ReadFile(fp)
	require.NoError(t, err)
	require.Equal(t, []byte("recovered"), got)
	require.Equal(t, int32(2), hits.Load())
	require.Equal(t, int32(1), retryProtoMajor.Load())
}
