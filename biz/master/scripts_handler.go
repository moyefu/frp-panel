package master

import (
	"net/http"

	"github.com/VaalaCat/frp-panel/scripts"
	"github.com/gin-gonic/gin"
)

var allowedInstallScripts = map[string]string{
	"agent-install.sh":            "agent-install.sh",
	"frp-panel-agent-install.sh":  "agent-install.sh",
	"agent-install.ps1":           "agent-install.ps1",
	"frp-panel-agent-install.ps1": "agent-install.ps1",
	"agent-install.bat":           "agent-install.bat",
	"frp-panel-agent-install.bat": "agent-install.bat",
}

// ServeInstallScript 提供内置的跨平台 Agent 一键安装脚本（免鉴权）。
func ServeInstallScript(c *gin.Context) {
	fileName, ok := allowedInstallScripts[c.Param("name")]
	if !ok {
		c.String(http.StatusNotFound, "404 page not found")
		return
	}
	content, err := scripts.FS.ReadFile(fileName)
	if err != nil {
		c.String(http.StatusNotFound, "404 page not found")
		return
	}
	c.Header("Cache-Control", "public, max-age=300")
	c.Data(http.StatusOK, "text/plain; charset=utf-8", content)
}
