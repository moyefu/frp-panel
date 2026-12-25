package agent

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
)

// UpdateAgent 更新节点显示名称（带版本乐观锁），不影响节点 ID、凭据或已有连接。
func UpdateAgent(ctx *app.Context, req *pb.AgentInfo) (*pb.GetAgentResponse, error) {
	user := common.GetUserInfo(ctx)
	if user == nil || !user.Valid() {
		return nil, fmt.Errorf("invalid user")
	}
	id := strings.TrimSpace(req.GetAgentId())
	name := strings.TrimSpace(req.GetName())
	expectedVersion := req.GetVersion()
	if id == "" || name == "" || utf8.RuneCountInString(name) > 255 || expectedVersion < 1 {
		return nil, fmt.Errorf("invalid agent update")
	}
	record, err := dao.NewQuery(ctx).GetAgent(user, id)
	if err != nil {
		return nil, err
	}
	record.Name = name
	if err := dao.NewMutation(ctx).UpdateAgentName(user, expectedVersion, record); err != nil {
		return nil, err
	}
	return &pb.GetAgentResponse{
		Status: &pb.Status{Code: pb.RespCode_RESP_CODE_SUCCESS, Message: "ok"},
		Agent:  record.ToPB(),
	}, nil
}
