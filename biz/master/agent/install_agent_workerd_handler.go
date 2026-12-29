package agent

import (
	"context"
	"fmt"
	"time"

	bizupgrade "github.com/VaalaCat/frp-panel/biz/common/upgrade"
	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/VaalaCat/frp-panel/services/rpc"
)

func InstallAgentWorkerd(ctx *app.Context, req *pb.InstallAgentWorkerdRequest) (*pb.CommonResponse, error) {
	if _, err := dao.NewQuery(ctx).GetAgent(common.GetUserInfo(ctx), req.GetAgentId()); err != nil {
		return nil, err
	}
	bizupgrade.DefaultTracker().RecordInstallDispatched(req.GetAgentId(), bizupgrade.ComponentWorkerd, req.GetDownloadUrl())
	callCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	response := &pb.CommonResponse{}
	if err := rpc.CallAgentTyped(app.NewContext(callCtx, ctx.GetApp()), req.GetAgentId(), pb.Event_EVENT_INSTALL_WORKERD, req, response); err != nil {
		bizupgrade.DefaultTracker().RecordInstallResult(req.GetAgentId(), bizupgrade.ComponentWorkerd, "", err)
		return nil, err
	}
	if response.GetStatus().GetCode() == pb.RespCode_RESP_CODE_SUCCESS {
		bizupgrade.DefaultTracker().RecordInstallResult(req.GetAgentId(), bizupgrade.ComponentWorkerd, "", nil)
		bizupgrade.DefaultTracker().MarkWorkerdInstalled(req.GetAgentId(), "")
	} else {
		bizupgrade.DefaultTracker().RecordInstallResult(req.GetAgentId(), bizupgrade.ComponentWorkerd, "", fmt.Errorf("%s", response.GetStatus().GetMessage()))
	}
	return response, nil
}
