package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newUpdateAgentTestDB(t *testing.T) app.Application {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Agent{}))
	dbm := models.NewDBManager(defs.DBTypeSQLite3)
	dbm.SetDB(defs.DBTypeSQLite3, defs.DBRoleDefault, db)
	instance := app.NewApp()
	instance.SetDBManager(dbm)
	return instance
}

func TestUpdateAgentRename(t *testing.T) {
	instance := newUpdateAgentTestDB(t)
	owner := &models.UserEntity{UserID: 1, TenantID: 1, Status: models.STATUS_NORMAL}
	other := &models.UserEntity{UserID: 2, TenantID: 1, Status: models.STATUS_NORMAL}
	ownerCtx := app.NewContext(context.WithValue(context.Background(), defs.UserInfoKey, owner), instance)
	otherCtx := app.NewContext(context.WithValue(context.Background(), defs.UserInfoKey, other), instance)

	created, err := CreateAgent(ownerCtx, &pb.CreateAgentRequest{Name: "old-name"})
	require.NoError(t, err)
	agentID := created.GetAgent().GetAgentId()
	origSecret := created.GetSecret()

	// Rename trims whitespace, increments version, keeps secret untouched, omits secret in response.
	updated, err := UpdateAgent(ownerCtx, &pb.AgentInfo{AgentId: agentID, Name: "  new-name  ", Version: 1})
	require.NoError(t, err)
	require.Equal(t, pb.RespCode_RESP_CODE_SUCCESS, updated.GetStatus().GetCode())
	require.Equal(t, "new-name", updated.GetAgent().GetName())
	require.EqualValues(t, 2, updated.GetAgent().GetVersion())
	require.Empty(t, updated.GetSecret())

	saved, err := dao.NewQuery(ownerCtx).GetAgent(owner, agentID)
	require.NoError(t, err)
	require.Equal(t, "new-name", saved.Name)
	require.Equal(t, origSecret, saved.Secret)
	require.Equal(t, pb.AgentDesiredState_AGENT_DESIRED_STATE_RUNNING, saved.DesiredState)

	// Stale version conflict.
	_, err = UpdateAgent(ownerCtx, &pb.AgentInfo{AgentId: agentID, Name: "stale", Version: 1})
	require.ErrorIs(t, err, dao.ErrAgentVersionConflict)

	// Empty and >255-rune names are rejected.
	_, err = UpdateAgent(ownerCtx, &pb.AgentInfo{AgentId: agentID, Name: "   ", Version: 2})
	require.Error(t, err)
	_, err = UpdateAgent(ownerCtx, &pb.AgentInfo{AgentId: agentID, Name: strings.Repeat("x", 256), Version: 2})
	require.Error(t, err)

	// Non-owner cannot rename.
	_, err = UpdateAgent(otherCtx, &pb.AgentInfo{AgentId: agentID, Name: "hijack", Version: 2})
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}
