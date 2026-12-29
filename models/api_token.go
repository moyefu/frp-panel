package models

import (
	"time"

	"github.com/VaalaCat/frp-panel/defs"
)

type APIToken struct {
	ID          string `gorm:"size:36;primaryKey"`
	Type        string `gorm:"size:16;index;default:'join'"`
	Name        string
	Remark      string               `gorm:"type:text"`
	TokenPrefix string               `gorm:"size:32"`
	TenantID    int
	OwnerUserID int
	TokenHash   string               `gorm:"size:64;uniqueIndex;not null" json:"-"`
	Scopes      []string             `gorm:"serializer:json"`
	Permissions []defs.APIPermission `gorm:"serializer:json"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
	ExpiresAt   *time.Time
	RevokedAt   *time.Time
	LastUsedAt  *time.Time
}

// EffectiveType returns the token type, treating legacy empty values as join tokens.
func (t APIToken) EffectiveType() string {
	if t.Type == "" {
		return defs.TokenTypeJoin
	}
	return t.Type
}

// TableName 返回 API Token 的表名。
func (*APIToken) TableName() string {
	// 1. 使用核心库的 api_tokens 表。
	return "api_tokens"
}
