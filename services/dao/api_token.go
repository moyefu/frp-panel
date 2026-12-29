package dao

import (
	"encoding/json"
	"time"

	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
)

// UpdateAPITokenFields carries editable metadata and permissions for API/MCP tokens.
type UpdateAPITokenFields struct {
	Name        string
	Remark      string
	Scopes      []string
	Permissions []defs.APIPermission
	ExpiresAt   *time.Time
	UpdatedAt   time.Time
}

// APITokenQuery 查询核心库中的 API Token。
type APITokenQuery interface {
	// GetAPITokenByHash 按哈希读取令牌。
	GetAPITokenByHash(hash string) (*models.APIToken, error)
	// GetAPITokenByID 按属主和 ID 读取令牌。
	GetAPITokenByID(user models.UserInfo, id string) (*models.APIToken, error)
	// ListAPITokens 按创建时间倒序读取账户自己的令牌。
	ListAPITokens(user models.UserInfo) ([]models.APIToken, error)
}

// APITokenMutation 写入核心库中的 API Token。
type APITokenMutation interface {
	// TouchAPIToken 更新令牌的最近使用时间。
	TouchAPIToken(id string, usedAt time.Time) error
	// CreateAPIToken 保存账户自己的令牌。
	CreateAPIToken(user models.UserInfo, token *models.APIToken) error
	// UpdateAPIToken 更新账户自己的 API/MCP 令牌并返回最新记录和哈希。
	UpdateAPIToken(user models.UserInfo, id string, fields UpdateAPITokenFields) (*models.APIToken, string, error)
	// RevokeAPIToken 撤销账户自己的令牌并返回其哈希。
	RevokeAPIToken(user models.UserInfo, id string, at time.Time) (hash string, err error)
	// RestoreAPIToken 恢复账户自己的已撤销令牌并返回其哈希。
	RestoreAPIToken(user models.UserInfo, id string, at time.Time) (hash string, err error)
	// DeleteAPIToken 删除账户自己的令牌并返回其哈希。
	DeleteAPIToken(user models.UserInfo, id string) (hash string, err error)
}

type apiTokenQuery struct{ *queryImpl }
type apiTokenMutation struct{ *mutationImpl }

// GetAPITokenByHash 按哈希读取令牌。
func (q *apiTokenQuery) GetAPITokenByHash(hash string) (*models.APIToken, error) {
	// 1. 从核心库按哈希取一条记录。
	var token models.APIToken
	if err := q.db().WithContext(requestDBContext(q.ctx)).Take(&token, "token_hash = ?", hash).Error; err != nil {
		return nil, err
	}
	return &token, nil
}

// GetAPITokenByID 按属主和 ID 读取令牌。
func (q *apiTokenQuery) GetAPITokenByID(user models.UserInfo, id string) (*models.APIToken, error) {
	var token models.APIToken
	if err := q.db().WithContext(requestDBContext(q.ctx)).Take(&token,
		"id = ? AND tenant_id = ? AND owner_user_id = ?", id, user.GetTenantID(), user.GetUserID()).Error; err != nil {
		return nil, err
	}
	return &token, nil
}

// TouchAPIToken 更新令牌的最近使用时间。
func (m *apiTokenMutation) TouchAPIToken(id string, usedAt time.Time) error {
	// 1. 按令牌 ID 写入最近使用时间。
	return m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx)).
		Model(&models.APIToken{}).Where("id = ?", id).Update("last_used_at", usedAt).Error
}

// ListAPITokens 按创建时间倒序读取账户自己的令牌。
func (q *apiTokenQuery) ListAPITokens(user models.UserInfo) ([]models.APIToken, error) {
	// 1. 按租户和用户过滤所有令牌，包括已撤销项。
	var tokens []models.APIToken
	err := q.db().WithContext(requestDBContext(q.ctx)).
		Where("tenant_id = ? AND owner_user_id = ?", user.GetTenantID(), user.GetUserID()).
		Order("created_at DESC").Find(&tokens).Error
	return tokens, err
}

// CreateAPIToken 保存账户自己的令牌。
func (m *apiTokenMutation) CreateAPIToken(user models.UserInfo, token *models.APIToken) error {
	// 1. 从登录账户填入租户和用户，补齐默认类型后再写核心库。
	token.TenantID = user.GetTenantID()
	token.OwnerUserID = user.GetUserID()
	if token.Type == "" {
		token.Type = defs.TokenTypeJoin
	}
	return m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx)).Create(token).Error
}

// UpdateAPIToken 更新账户自己的 API/MCP 令牌并返回最新记录和哈希。
func (m *apiTokenMutation) UpdateAPIToken(user models.UserInfo, id string, fields UpdateAPITokenFields) (*models.APIToken, string, error) {
	db := m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx))
	var token models.APIToken
	if err := db.Take(&token,
		"id = ? AND tenant_id = ? AND owner_user_id = ?", id, user.GetTenantID(), user.GetUserID()).Error; err != nil {
		return nil, "", err
	}

	scopesJSON, err := json.Marshal(fields.Scopes)
	if err != nil {
		return nil, "", err
	}
	permsJSON, err := json.Marshal(fields.Permissions)
	if err != nil {
		return nil, "", err
	}
	// Explicit map guarantees empty remark and nil expires_at overwrite existing values.
	updates := map[string]any{
		"name":        fields.Name,
		"remark":      fields.Remark,
		"scopes":      string(scopesJSON),
		"permissions": string(permsJSON),
		"expires_at":  fields.ExpiresAt,
		"updated_at":  fields.UpdatedAt,
	}
	if err := db.Model(&models.APIToken{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		return nil, "", err
	}

	token.Name = fields.Name
	token.Remark = fields.Remark
	token.Scopes = fields.Scopes
	token.Permissions = fields.Permissions
	token.ExpiresAt = fields.ExpiresAt
	token.UpdatedAt = fields.UpdatedAt
	return &token, token.TokenHash, nil
}

// RevokeAPIToken 撤销账户自己的令牌并返回其哈希。
func (m *apiTokenMutation) RevokeAPIToken(user models.UserInfo, id string, at time.Time) (string, error) {
	// 1. 查询属于当前租户和用户的令牌。
	db := m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx))
	var token models.APIToken
	if err := db.Select("token_hash", "revoked_at").Take(&token,
		"id = ? AND tenant_id = ? AND owner_user_id = ?", id, user.GetTenantID(), user.GetUserID()).Error; err != nil {
		return "", err
	}

	// 2. 写入首次撤销时间，返回供缓存清除的哈希。
	if token.RevokedAt == nil {
		if err := db.Model(&models.APIToken{}).Where("id = ?", id).Updates(map[string]any{
			"revoked_at": at,
			"updated_at": at,
		}).Error; err != nil {
			return "", err
		}
	}
	return token.TokenHash, nil
}

// RestoreAPIToken 恢复账户自己的已撤销令牌并返回其哈希。
func (m *apiTokenMutation) RestoreAPIToken(user models.UserInfo, id string, at time.Time) (string, error) {
	db := m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx))
	var token models.APIToken
	if err := db.Select("token_hash", "revoked_at").Take(&token,
		"id = ? AND tenant_id = ? AND owner_user_id = ?", id, user.GetTenantID(), user.GetUserID()).Error; err != nil {
		return "", err
	}
	if token.RevokedAt != nil {
		if err := db.Model(&models.APIToken{}).Where("id = ?", id).Updates(map[string]any{
			"revoked_at": nil,
			"updated_at": at,
		}).Error; err != nil {
			return "", err
		}
	}
	return token.TokenHash, nil
}

// DeleteAPIToken 删除账户自己的令牌并返回其哈希。
func (m *apiTokenMutation) DeleteAPIToken(user models.UserInfo, id string) (string, error) {
	db := m.ctx.GetApp().GetDBManager().GetDefaultDB().WithContext(requestDBContext(m.ctx))
	var token models.APIToken
	if err := db.Select("token_hash").Take(&token,
		"id = ? AND tenant_id = ? AND owner_user_id = ?", id, user.GetTenantID(), user.GetUserID()).Error; err != nil {
		return "", err
	}
	if err := db.Delete(&models.APIToken{}, "id = ?", id).Error; err != nil {
		return "", err
	}
	return token.TokenHash, nil
}
