package agent

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	bizupgrade "github.com/VaalaCat/frp-panel/biz/common/upgrade"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/gin-gonic/gin"
)

const (
	releaseCacheTTL          = 10 * time.Minute
	maxReleasesResponseBytes = 2 * 1024 * 1024
)

// GithubReleaseInfo 描述单个 GitHub Release 版本条目。
type GithubReleaseInfo struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Prerelease  bool   `json:"prerelease"`
	PublishedAt string `json:"published_at,omitempty"`
	HTMLURL     string `json:"html_url,omitempty"`
}

// AgentReleasesResult 返回仓库可选版本与最新稳定版本号。
type AgentReleasesResult struct {
	Repo          string              `json:"repo"`
	LatestVersion string              `json:"latest_version"`
	FetchedAtMs   int64               `json:"fetched_at_ms"`
	Cached        bool                `json:"cached"`
	Source        string              `json:"source"`
	Releases      []GithubReleaseInfo `json:"releases"`
}

type githubAPIRelease struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
	PublishedAt string `json:"published_at"`
	HTMLURL     string `json:"html_url"`
}

type atomFeed struct {
	Entries []atomEntry `xml:"entry"`
}

type atomEntry struct {
	Title   string   `xml:"title"`
	Updated string   `xml:"updated"`
	Link    atomLink `xml:"link"`
}

type atomLink struct {
	Href string `xml:"href,attr"`
}

type releaseSemver struct {
	major      int
	minor      int
	patch      int
	prerelease string
}

var releaseSemverRe = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?$`)

func parseReleaseSemver(raw string) (releaseSemver, bool) {
	m := releaseSemverRe.FindStringSubmatch(strings.TrimSpace(raw))
	if m == nil {
		return releaseSemver{}, false
	}
	major, err1 := strconv.Atoi(m[1])
	minor, err2 := strconv.Atoi(m[2])
	patch, err3 := strconv.Atoi(m[3])
	if err1 != nil || err2 != nil || err3 != nil {
		return releaseSemver{}, false
	}
	return releaseSemver{
		major:      major,
		minor:      minor,
		patch:      patch,
		prerelease: m[4],
	}, true
}

func isNumericIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func comparePrereleaseIdentifiers(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" {
		return 1
	}
	if b == "" {
		return -1
	}
	partsA := strings.Split(a, ".")
	partsB := strings.Split(b, ".")
	limit := len(partsA)
	if len(partsB) < limit {
		limit = len(partsB)
	}
	for i := 0; i < limit; i++ {
		idA, idB := partsA[i], partsB[i]
		if idA == idB {
			continue
		}
		numA, numB := isNumericIdentifier(idA), isNumericIdentifier(idB)
		if numA && numB {
			nA, errA := strconv.Atoi(idA)
			nB, errB := strconv.Atoi(idB)
			if errA == nil && errB == nil {
				if nA < nB {
					return -1
				}
				return 1
			}
		}
		if numA != numB {
			if numA {
				return -1
			}
			return 1
		}
		if idA < idB {
			return -1
		}
		return 1
	}
	if len(partsA) < len(partsB) {
		return -1
	}
	if len(partsA) > len(partsB) {
		return 1
	}
	return 0
}

func compareReleaseSemver(a, b releaseSemver) int {
	if a.major != b.major {
		if a.major < b.major {
			return -1
		}
		return 1
	}
	if a.minor != b.minor {
		if a.minor < b.minor {
			return -1
		}
		return 1
	}
	if a.patch != b.patch {
		if a.patch < b.patch {
			return -1
		}
		return 1
	}
	return comparePrereleaseIdentifiers(a.prerelease, b.prerelease)
}

func normalizeReleases(raw []GithubReleaseInfo) (latestVersion string, sorted []GithubReleaseInfo) {
	seen := make(map[string]struct{}, len(raw))
	list := make([]GithubReleaseInfo, 0, len(raw))
	var (
		hasLatest    bool
		latestSemver releaseSemver
	)
	for _, r := range raw {
		tag := strings.TrimSpace(r.TagName)
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		r.TagName = tag
		if strings.TrimSpace(r.Name) == "" {
			r.Name = tag
		}
		list = append(list, r)
		if !r.Prerelease {
			if sv, ok := parseReleaseSemver(tag); ok && sv.prerelease == "" {
				if !hasLatest || compareReleaseSemver(sv, latestSemver) > 0 {
					hasLatest = true
					latestSemver = sv
					latestVersion = tag
				}
			}
		}
	}

	sort.SliceStable(list, func(i, j int) bool {
		si, oki := parseReleaseSemver(list[i].TagName)
		sj, okj := parseReleaseSemver(list[j].TagName)
		stableI := oki && !list[i].Prerelease && si.prerelease == ""
		stableJ := okj && !list[j].Prerelease && sj.prerelease == ""
		if stableI != stableJ {
			return stableI
		}
		if oki && okj {
			if cmp := compareReleaseSemver(si, sj); cmp != 0 {
				return cmp > 0
			}
		} else if oki != okj {
			return oki
		}
		return list[i].PublishedAt > list[j].PublishedAt
	})
	return latestVersion, list
}

func isPrereleaseTag(tag string) bool {
	lower := strings.ToLower(tag)
	return strings.Contains(lower, "alpha") || strings.Contains(lower, "beta") || strings.Contains(lower, "rc")
}

type releaseFetcher struct {
	repo       string
	apiURL     string
	atomURL    string
	httpClient *http.Client
	ttl        time.Duration
	now        func() time.Time

	mu     sync.Mutex
	cached *AgentReleasesResult
}

func newDefaultReleaseFetcher() *releaseFetcher {
	return &releaseFetcher{
		repo:       bizupgrade.DefaultGithubRepo,
		apiURL:     fmt.Sprintf("https://api.github.com/repos/%s/releases?per_page=30", bizupgrade.DefaultGithubRepo),
		atomURL:    fmt.Sprintf("https://github.com/%s/releases.atom", bizupgrade.DefaultGithubRepo),
		httpClient: &http.Client{Timeout: 10 * time.Second},
		ttl:        releaseCacheTTL,
		now:        time.Now,
	}
}

var defaultReleaseFetcher = newDefaultReleaseFetcher()

func (f *releaseFetcher) fetchFromAPI(ctx context.Context) ([]GithubReleaseInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "frp-panel")
	req.Header.Set("Accept", "application/vnd.github+json")
	if token := strings.TrimSpace(os.Getenv("GITHUB_TOKEN")); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := f.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github api HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReleasesResponseBytes))
	if err != nil {
		return nil, err
	}
	var raw []githubAPIRelease
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	out := make([]GithubReleaseInfo, 0, len(raw))
	for _, r := range raw {
		if r.Draft || strings.TrimSpace(r.TagName) == "" {
			continue
		}
		out = append(out, GithubReleaseInfo{
			TagName:     r.TagName,
			Name:        r.Name,
			Prerelease:  r.Prerelease,
			PublishedAt: r.PublishedAt,
			HTMLURL:     r.HTMLURL,
		})
	}
	return out, nil
}

func (f *releaseFetcher) fetchFromAtom(ctx context.Context, githubProxy string) ([]GithubReleaseInfo, error) {
	target := f.atomURL
	if proxy := strings.TrimRight(strings.TrimSpace(githubProxy), "/"); proxy != "" {
		target = proxy + "/" + f.atomURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "frp-panel")
	resp, err := f.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github atom HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReleasesResponseBytes))
	if err != nil {
		return nil, err
	}
	var feed atomFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, err
	}
	out := make([]GithubReleaseInfo, 0, len(feed.Entries))
	for _, entry := range feed.Entries {
		tag := extractTagFromReleaseLink(entry.Link.Href)
		if tag == "" {
			tag = strings.TrimSpace(entry.Title)
		}
		if tag == "" {
			continue
		}
		out = append(out, GithubReleaseInfo{
			TagName:     tag,
			Name:        strings.TrimSpace(entry.Title),
			Prerelease:  isPrereleaseTag(tag),
			PublishedAt: strings.TrimSpace(entry.Updated),
			HTMLURL:     strings.TrimSpace(entry.Link.Href),
		})
	}
	return out, nil
}

func extractTagFromReleaseLink(href string) string {
	const marker = "/releases/tag/"
	idx := strings.Index(href, marker)
	if idx < 0 {
		return ""
	}
	tag := href[idx+len(marker):]
	if q := strings.IndexAny(tag, "?#"); q >= 0 {
		tag = tag[:q]
	}
	if decoded, err := url.PathUnescape(tag); err == nil {
		tag = decoded
	}
	return strings.TrimSpace(tag)
}

func (f *releaseFetcher) get(ctx context.Context, githubProxy string, refresh bool) (*AgentReleasesResult, error) {
	now := f.now()
	f.mu.Lock()
	cached := f.cached
	if !refresh && cached != nil && now.Sub(time.UnixMilli(cached.FetchedAtMs)) < f.ttl {
		copyVal := *cached
		copyVal.Cached = true
		f.mu.Unlock()
		return &copyVal, nil
	}
	f.mu.Unlock()

	raw, err := f.fetchFromAPI(ctx)
	source := "github_api"
	if err != nil {
		apiErr := err
		raw, err = f.fetchFromAtom(ctx, githubProxy)
		source = "github_atom"
		if err != nil {
			f.mu.Lock()
			stale := f.cached
			f.mu.Unlock()
			if stale != nil {
				copyVal := *stale
				copyVal.Cached = true
				return &copyVal, nil
			}
			return nil, fmt.Errorf("fetch releases failed: api=(%v), atom=(%v)", apiErr, err)
		}
	}

	latestVersion, sorted := normalizeReleases(raw)
	result := &AgentReleasesResult{
		Repo:          f.repo,
		LatestVersion: latestVersion,
		FetchedAtMs:   now.UnixMilli(),
		Cached:        false,
		Source:        source,
		Releases:      sorted,
	}
	f.mu.Lock()
	f.cached = result
	f.mu.Unlock()
	return result, nil
}

// GetAgentReleasesData returns available Agent release versions with caching and Atom fallback.
func GetAgentReleasesData(ctx *app.Context, forceRefresh bool) (*AgentReleasesResult, error) {
	var proxyURL string
	if ctx.GetApp() != nil {
		proxyURL = ctx.GetApp().GetConfig().App.GithubProxyUrl
	}
	return defaultReleaseFetcher.get(ctx, proxyURL, forceRefresh)
}

// GetAgentReleases 返回 GitHub 仓库可选版本列表及最新稳定版本号（带 10 分钟缓存及 Atom 回退）。
func GetAgentReleases(appInstance app.Application) gin.HandlerFunc {
	return func(c *gin.Context) {
		refreshParam := strings.ToLower(strings.TrimSpace(c.Query("refresh")))
		refresh := refreshParam == "1" || refreshParam == "true"
		res, err := GetAgentReleasesData(app.NewContext(c.Request.Context(), appInstance), refresh)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"code": 502, "msg": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"code": 200, "msg": "success", "body": res})
	}
}
