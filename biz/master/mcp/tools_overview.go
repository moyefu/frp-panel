package mcp

import (
	"encoding/json"
	"time"

	"github.com/VaalaCat/frp-panel/biz/master/platform"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/services/app"
)

func registerOverviewTools(r *Registry) {
	r.Register(Tool{
		Name:        "get_platform_info",
		Description: "Get Master platform base info, RPC/API URLs, agent release tag, and resource counts.",
		Scope:       "platform:read",
		Annotations: readOnlyAnnotations("Get Platform Info"),
		InputSchema: objSchema(nil),
		Handler: func(ctx *app.Context, _ models.UserInfo, _ models.APIToken, _ json.RawMessage) (any, error) {
			return platform.GetPlatformInfoData(ctx)
		},
	})

	r.Register(Tool{
		Name:        "get_platform_overview",
		Description: "Get full platform runtime overview including agents, FRP clients/servers, workers, WireGuard interfaces/links, and load series.",
		Scope:       "platform:read",
		Annotations: readOnlyAnnotations("Get Platform Overview"),
		InputSchema: objSchema(nil),
		Handler: func(ctx *app.Context, user models.UserInfo, _ models.APIToken, _ json.RawMessage) (any, error) {
			return platform.GetPlatformOverviewData(ctx, user)
		},
	})

	r.Register(Tool{
		Name:        "get_overview_traffic",
		Description: "Get global FRP traffic overview aggregated by day and proxy type.",
		Scope:       "platform:read",
		Annotations: readOnlyAnnotations("Get Overview Traffic"),
		InputSchema: objSchema(map[string]any{
			"start_day": strProp("Start date in YYYY-MM-DD format"),
			"end_day":   strProp("End date in YYYY-MM-DD format"),
		}),
		Handler: func(ctx *app.Context, user models.UserInfo, _ models.APIToken, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				StartDay string `json:"start_day"`
				EndDay   string `json:"end_day"`
			}](args)
			if err != nil {
				return nil, err
			}
			if in.StartDay == "" && in.EndDay == "" {
				now := time.Now()
				in.EndDay = now.Format("2006-01-02")
				in.StartDay = now.AddDate(0, 0, -6).Format("2006-01-02")
			}
			return platform.GetOverviewTrafficData(ctx, user, in.StartDay, in.EndDay)
		},
	})
}
