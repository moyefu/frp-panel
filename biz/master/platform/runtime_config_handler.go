package platform

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"

	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/conf"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/geoip"
	"github.com/gin-gonic/gin"
	"golang.org/x/net/http/httpguts"
)

var (
	agentReleaseTagPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)
	runtimeConfigSavesMu   sync.Mutex
)

// GetRuntimeConfig 返回当前已发布的运行时配置。
func GetRuntimeConfig(instance app.Application) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 1. 读取当前配置并返回统一的 API 响应。
		common.OKResp(c, GetRuntimeConfigData(instance))
	}
}

// GetRuntimeConfigData returns the active runtime config response.
func GetRuntimeConfigData(instance app.Application) *pb.RuntimeConfigResponse {
	return runtimeConfigResponse(instance, instance.GetRuntimeConfig())
}

// UpdateRuntimeConfigData validates, persists, and publishes runtime config updates.
func UpdateRuntimeConfigData(ctx *app.Context, req *pb.UpdateRuntimeConfigRequest) (*pb.RuntimeConfigResponse, int, error) {
	instance := ctx.GetApp()
	cfg := models.RuntimeConfig{ClientIPHeaders: make([]string, 0, len(req.GetClientIpHeaders()))}
	seen := make(map[string]struct{}, len(req.GetClientIpHeaders()))
	for _, header := range req.GetClientIpHeaders() {
		header = strings.TrimSpace(header)
		if header == "" {
			continue
		}
		if !httpguts.ValidHeaderFieldName(header) {
			return nil, http.StatusInternalServerError, fmt.Errorf("invalid HTTP header field name: %q", header)
		}
		key := strings.ToLower(header)
		if _, exists := seen[key]; !exists {
			seen[key] = struct{}{}
			cfg.ClientIPHeaders = append(cfg.ClientIPHeaders, header)
		}
	}

	tag := strings.TrimSpace(req.GetAgentReleaseTag())
	if tag != "" && (!agentReleaseTagPattern.MatchString(tag) || strings.Contains(tag, "..")) {
		return nil, http.StatusBadRequest, fmt.Errorf("invalid Agent release tag: %q", tag)
	}
	cfg.AgentReleaseTag = tag

	cfg.GeoIPDBURL = strings.TrimSpace(req.GetGeoipDbUrl())
	if cfg.GeoIPDBURL != "" && !geoip.IsPanelDBURLValid(cfg.GeoIPDBURL) {
		return nil, http.StatusBadRequest, fmt.Errorf("invalid GeoIP database URL")
	}

	runtimeConfigSavesMu.Lock()
	defer runtimeConfigSavesMu.Unlock()
	if req.GeoipDbUrl == nil {
		cfg.GeoIPDBURL = instance.GetRuntimeConfig().GeoIPDBURL
	}
	if err := dao.NewMutation(ctx).SaveRuntimeConfig(ctx, cfg); err != nil {
		return nil, http.StatusInternalServerError, err
	}
	if req.GeoipDbUrl != nil {
		if resolver, ok := instance.GetGeoIPResolver().(*geoip.Resolver); ok {
			resolver.SetPanelDBURL(cfg.GeoIPDBURL)
		}
	}
	instance.SetRuntimeConfig(cfg)
	return runtimeConfigResponse(instance, cfg), http.StatusOK, nil
}

// UpdateRuntimeConfig 校验、持久化并发布运行时配置。
func UpdateRuntimeConfig(instance app.Application) gin.HandlerFunc {
	return func(c *gin.Context) {
		req, err := common.GetProtoRequest[pb.UpdateRuntimeConfigRequest](c)
		if err != nil {
			common.ErrResp[pb.CommonResponse](c, nil, err.Error())
			return
		}
		resp, status, err := UpdateRuntimeConfigData(app.NewContext(c, instance), req)
		if err != nil {
			if status == http.StatusBadRequest {
				invalidRuntimeConfig(c, err.Error())
			} else {
				common.ErrResp[pb.CommonResponse](c, nil, err.Error())
			}
			return
		}
		common.OKResp(c, resp)
	}
}

// runtimeConfigResponse 编码配置和 API 成功状态。
func runtimeConfigResponse(instance app.Application, cfg models.RuntimeConfig) *pb.RuntimeConfigResponse {
	// 1. 读取已保存地址的下载状态。
	var geoIPDBStatus pb.GeoIPDBStatus
	if resolver, ok := instance.GetGeoIPResolver().(*geoip.Resolver); ok {
		geoIPDBStatus = resolver.GetPanelDBStatus(cfg.GeoIPDBURL)
	}

	// 2. 输出运行时配置和下载状态。
	return &pb.RuntimeConfigResponse{
		Status:                 &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
		ClientIpHeaders:        cfg.ClientIPHeaders,
		AgentReleaseTag:        cfg.AgentReleaseTag,
		DefaultAgentReleaseTag: conf.GetReleaseTag(),
		GeoipDbUrl:             cfg.GeoIPDBURL,
		GeoipDbStatus:          geoIPDBStatus,
	}
}

// invalidRuntimeConfig 返回系统设置校验失败的响应。
func invalidRuntimeConfig(c *gin.Context, message string) {
	// 1. 按请求格式输出无效配置响应。
	if c.ContentType() == "application/x-protobuf" {
		c.ProtoBuf(http.StatusBadRequest, &pb.CommonResponse{
			Status: &pb.Status{Code: pb.RespCode_RESP_CODE_INVALID, Message: message},
		})
	} else {
		c.JSON(http.StatusBadRequest, &common.Result{Code: http.StatusBadRequest, Msg: message})
	}
}
