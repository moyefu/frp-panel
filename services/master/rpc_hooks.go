package master

import (
	"context"
	"time"

	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/rpc"
)

func init() {
	rpc.UpdateAgentLastSeenAtHook = func(ctx context.Context, instance app.Application, agentID string, seen time.Time) error {
		return dao.NewMutation(app.NewContext(ctx, instance)).UpdateAgentLastSeenAt(agentID, seen)
	}
}
