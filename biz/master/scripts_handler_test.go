package master

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestServeInstallScript(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/scripts/:name", ServeInstallScript)

	for _, tc := range []struct {
		path    string
		wantSub string
	}{
		{"/scripts/agent-install.sh", "#!/bin/sh"},
		{"/scripts/frp-panel-agent-install.sh", "#!/bin/sh"},
		{"/scripts/agent-install.ps1", "$GithubProxy"},
		{"/scripts/frp-panel-agent-install.ps1", "$GithubProxy"},
		{"/scripts/agent-install.bat", "agent-install.ps1"},
		{"/scripts/frp-panel-agent-install.bat", "agent-install.ps1"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			require.Equal(t, http.StatusOK, rec.Code)
			require.Contains(t, rec.Header().Get("Content-Type"), "text/plain")
			require.Contains(t, rec.Body.String(), tc.wantSub)
		})
	}

	for _, bad := range []string{
		"/scripts/unknown.sh",
		"/scripts/embed.go",
		"/scripts/../go.mod",
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, bad, nil))
		require.NotEqual(t, http.StatusOK, rec.Code)
	}
}
