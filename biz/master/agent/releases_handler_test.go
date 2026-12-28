package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestReleaseFetcherAPIAndCache(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_ = json.NewEncoder(w).Encode([]githubAPIRelease{
			{TagName: "alpha", Name: "alpha", Prerelease: true, PublishedAt: "2026-12-25T04:02:27Z"},
			{TagName: "latest", Name: "latest", Prerelease: false, PublishedAt: "2026-12-25T04:00:05Z"},
			{TagName: "v0.2.0", Name: "v0.2.0", PublishedAt: "2026-12-24T03:36:21Z"},
			{TagName: "v0.2.2", Name: "v0.2.2", PublishedAt: "2026-12-25T03:57:17Z"},
			{TagName: "v0.2.1", Name: "v0.2.1", PublishedAt: "2026-12-25T02:03:31Z"},
			{TagName: "v0.9.9-draft", Name: "draft", Draft: true},
		})
	}))
	defer srv.Close()

	f := &releaseFetcher{
		repo:       "moyefu/frp-panel",
		apiURL:     srv.URL,
		atomURL:    srv.URL + "/unused",
		httpClient: srv.Client(),
		ttl:        10 * time.Minute,
		now:        time.Now,
	}

	res, err := f.get(context.Background(), "", false)
	require.NoError(t, err)
	require.Equal(t, "github_api", res.Source)
	require.False(t, res.Cached)
	require.Equal(t, "v0.2.2", res.LatestVersion)
	require.Len(t, res.Releases, 5)
	require.Equal(t, "v0.2.2", res.Releases[0].TagName)
	require.Equal(t, "v0.2.1", res.Releases[1].TagName)
	require.Equal(t, "v0.2.0", res.Releases[2].TagName)
	require.Equal(t, int32(1), hits.Load())

	// Second call hits cache
	res2, err := f.get(context.Background(), "", false)
	require.NoError(t, err)
	require.True(t, res2.Cached)
	require.Equal(t, int32(1), hits.Load())

	// Refresh bypasses cache
	res3, err := f.get(context.Background(), "", true)
	require.NoError(t, err)
	require.False(t, res3.Cached)
	require.Equal(t, int32(2), hits.Load())
}

func TestReleaseFetcherAtomFallback(t *testing.T) {
	atomXML := `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <entry>
    <title>v0.2.2</title>
    <updated>2026-12-25T04:00:00Z</updated>
    <link rel="alternate" type="text/html" href="https://github.com/moyefu/frp-panel/releases/tag/v0.2.2"/>
  </entry>
  <entry>
    <title>alpha</title>
    <updated>2026-12-25T04:02:00Z</updated>
    <link rel="alternate" type="text/html" href="https://github.com/moyefu/frp-panel/releases/tag/alpha"/>
  </entry>
  <entry>
    <title>v0.2.1</title>
    <updated>2026-12-25T02:00:00Z</updated>
    <link rel="alternate" type="text/html" href="https://github.com/moyefu/frp-panel/releases/tag/v0.2.1"/>
  </entry>
</feed>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/atom+xml")
		_, _ = w.Write([]byte(atomXML))
	}))
	defer srv.Close()

	f := &releaseFetcher{
		repo:       "moyefu/frp-panel",
		apiURL:     srv.URL + "/api",
		atomURL:    srv.URL + "/atom",
		httpClient: srv.Client(),
		ttl:        10 * time.Minute,
		now:        time.Now,
	}

	res, err := f.get(context.Background(), "", false)
	require.NoError(t, err)
	require.Equal(t, "github_atom", res.Source)
	require.Equal(t, "v0.2.2", res.LatestVersion)
	require.Len(t, res.Releases, 3)
	require.Equal(t, "v0.2.2", res.Releases[0].TagName)
	require.Equal(t, "v0.2.1", res.Releases[1].TagName)
	require.True(t, res.Releases[2].Prerelease)
}

func TestNormalizeReleasesSemverPrereleaseOrder(t *testing.T) {
	latest, sorted := normalizeReleases([]GithubReleaseInfo{
		{TagName: "alpha", Prerelease: true, PublishedAt: "2026-12-28T05:00:00Z"},
		{TagName: "v0.2.5-alpha", Prerelease: true, PublishedAt: "2026-12-26T00:00:00Z"},
		{TagName: "v0.2.5-alpha.2", Prerelease: true, PublishedAt: "2026-12-27T00:00:00Z"},
		{TagName: "v0.2.5-alpha.10", Prerelease: true, PublishedAt: "2026-12-28T00:00:00Z"},
		{TagName: "v0.2.5-alpha.1", Prerelease: true, PublishedAt: "2026-12-26T12:00:00Z"},
		{TagName: "v0.2.4", Prerelease: false, PublishedAt: "2026-12-25T00:00:00Z"},
	})
	require.Equal(t, "v0.2.4", latest)
	got := make([]string, 0, len(sorted))
	for _, r := range sorted {
		got = append(got, r.TagName)
	}
	require.Equal(t, []string{
		"v0.2.4",
		"v0.2.5-alpha.10",
		"v0.2.5-alpha.2",
		"v0.2.5-alpha.1",
		"v0.2.5-alpha",
		"alpha",
	}, got)
}
