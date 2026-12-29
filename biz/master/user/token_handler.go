package user

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/models"
	"github.com/VaalaCat/frp-panel/services/app"
	"github.com/VaalaCat/frp-panel/services/cache/apitoken"
	"github.com/VaalaCat/frp-panel/services/dao"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	maxTokenNameLen   = 128
	maxTokenRemarkLen = 500
)

type tokenDTO struct {
	ID           string               `json:"id"`
	Type         string               `json:"type"`
	Name         string               `json:"name"`
	Remark       string               `json:"remark"`
	TokenPrefix  string               `json:"token_prefix"`
	Scopes       []string             `json:"scopes"`
	Permissions  []defs.APIPermission `json:"permissions"`
	CreatedAtMs  int64                `json:"created_at_ms"`
	UpdatedAtMs  *int64               `json:"updated_at_ms,omitempty"`
	ExpiresAtMs  *int64               `json:"expires_at_ms,omitempty"`
	RevokedAtMs  *int64               `json:"revoked_at_ms,omitempty"`
	LastUsedAtMs *int64               `json:"last_used_at_ms,omitempty"`
}

type listTokensRequest struct {
	Type string `json:"type"`
}

type createTokenRequest struct {
	Type        string   `json:"type"`
	Name        string   `json:"name"`
	Remark      string   `json:"remark"`
	Scopes      []string `json:"scopes"`
	ExpiresAtMs *int64   `json:"expires_at_ms"`
}

type updateTokenRequest struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Remark         string   `json:"remark"`
	Scopes         []string `json:"scopes"`
	ExpiresAtMs    *int64   `json:"expires_at_ms"`
	ClearExpiresAt bool     `json:"clear_expires_at"`
}

type tokenIDRequest struct {
	ID string `json:"id"`
}

func toTokenDTO(t models.APIToken) tokenDTO {
	var updatedAtMs *int64
	if !t.UpdatedAt.IsZero() {
		ms := t.UpdatedAt.UnixMilli()
		updatedAtMs = &ms
	}
	scopes := t.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	perms := t.Permissions
	if perms == nil {
		perms = []defs.APIPermission{}
	}
	return tokenDTO{
		ID:           t.ID,
		Type:         t.EffectiveType(),
		Name:         t.Name,
		Remark:       t.Remark,
		TokenPrefix:  t.TokenPrefix,
		Scopes:       scopes,
		Permissions:  perms,
		CreatedAtMs:  t.CreatedAt.UnixMilli(),
		UpdatedAtMs:  updatedAtMs,
		ExpiresAtMs:  apiTokenTimeMillis(t.ExpiresAt),
		RevokedAtMs:  apiTokenTimeMillis(t.RevokedAt),
		LastUsedAtMs: apiTokenTimeMillis(t.LastUsedAt),
	}
}

func jsonError(c *gin.Context, status int, msg string) {
	c.Header(defs.TraceIDKey, c.GetString(defs.TraceIDKey))
	c.JSON(status, &common.Result{
		Code: status,
		Msg:  msg,
	})
}

func jsonOK(c *gin.Context, body any) {
	c.Header(defs.TraceIDKey, c.GetString(defs.TraceIDKey))
	c.JSON(http.StatusOK, common.OK(defs.ReqSuccess).WithBody(body))
}

func bindOptionalJSON(c *gin.Context, dst any) error {
	if c.Request.Body == nil || c.Request.ContentLength == 0 {
		return nil
	}
	err := c.ShouldBindJSON(dst)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func validateTokenMetadata(name, remark string) (string, string, error) {
	name = strings.TrimSpace(name)
	remark = strings.TrimSpace(remark)
	if name == "" {
		return "", "", errors.New("token name is required")
	}
	if utf8.RuneCountInString(name) > maxTokenNameLen {
		return "", "", errors.New("token name is too long")
	}
	if utf8.RuneCountInString(remark) > maxTokenRemarkLen {
		return "", "", errors.New("token remark is too long")
	}
	return name, remark, nil
}

// ListTokensJSON returns all tokens owned by the current user (optionally filtered by type)
// along with the permission module catalog visible to the user.
func (h APITokenHandler) ListTokensJSON(appInstance app.Application) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req listTokensRequest
		if err := bindOptionalJSON(c, &req); err != nil {
			jsonError(c, http.StatusBadRequest, "invalid request payload")
			return
		}
		filterType := strings.TrimSpace(req.Type)
		if filterType != "" && !defs.IsValidTokenType(filterType) {
			jsonError(c, http.StatusBadRequest, "invalid token type")
			return
		}

		ctx := app.NewContext(c, appInstance)
		u := common.GetUserInfo(ctx)
		tokens, err := dao.NewQuery(ctx).ListAPITokens(u)
		if err != nil {
			jsonError(c, http.StatusInternalServerError, err.Error())
			return
		}

		items := make([]tokenDTO, 0, len(tokens))
		for _, tok := range tokens {
			if filterType != "" && tok.EffectiveType() != filterType {
				continue
			}
			items = append(items, toTokenDTO(tok))
		}

		isAdmin := u != nil && u.IsAdmin()
		jsonOK(c, gin.H{
			"tokens": items,
			"catalog": gin.H{
				"api_modules": defs.TokenPermissionCatalog(defs.TokenTypeAPI, isAdmin),
				"mcp_modules": defs.TokenPermissionCatalog(defs.TokenTypeMCP, isAdmin),
			},
		})
	}
}

// CreateTokenJSON creates an API, Join, or MCP token and returns its plaintext once.
func (h APITokenHandler) CreateTokenJSON(appInstance app.Application) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req createTokenRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			jsonError(c, http.StatusBadRequest, "invalid request payload")
			return
		}
		tokenType := strings.TrimSpace(req.Type)
		if !defs.IsValidTokenType(tokenType) {
			jsonError(c, http.StatusBadRequest, "invalid token type")
			return
		}
		name, remark, err := validateTokenMetadata(req.Name, req.Remark)
		if err != nil {
			jsonError(c, http.StatusBadRequest, err.Error())
			return
		}

		var expiresAt *time.Time
		if req.ExpiresAtMs != nil {
			at := time.UnixMilli(*req.ExpiresAtMs)
			if !at.After(time.Now()) {
				jsonError(c, http.StatusBadRequest, "token expiration must be in the future")
				return
			}
			expiresAt = &at
		}

		ctx := app.NewContext(c, appInstance)
		u := common.GetUserInfo(ctx)
		isAdmin := u != nil && u.IsAdmin()

		var scopes []string
		var perms []defs.APIPermission
		if tokenType == defs.TokenTypeJoin {
			perms = defs.JoinTokenPermissions()
		} else {
			scopes, err = defs.NormalizeAndValidateScopes(tokenType, req.Scopes, isAdmin)
			if err != nil {
				status := http.StatusBadRequest
				if strings.Contains(err.Error(), "admin permission required") {
					status = http.StatusForbidden
				}
				jsonError(c, status, err.Error())
				return
			}
			if tokenType == defs.TokenTypeAPI {
				perms = defs.PermissionsForScopes(scopes, isAdmin)
			}
		}

		plaintext, displayPrefix := apitoken.GeneratePlaintext(tokenType)
		now := time.Now()
		token := &models.APIToken{
			ID:          uuid.NewString(),
			Type:        tokenType,
			Name:        name,
			Remark:      remark,
			TokenPrefix: displayPrefix,
			TokenHash:   apitoken.HashAPIToken(plaintext),
			Scopes:      scopes,
			Permissions: perms,
			CreatedAt:   now,
			UpdatedAt:   now,
			ExpiresAt:   expiresAt,
		}
		if err := dao.NewMutation(ctx).CreateAPIToken(u, token); err != nil {
			jsonError(c, http.StatusInternalServerError, err.Error())
			return
		}

		jsonOK(c, gin.H{
			"token": plaintext,
			"info":  toTokenDTO(*token),
		})
	}
}

// UpdateTokenJSON updates name, remark, scopes, and expiration for API or MCP tokens.
func (h APITokenHandler) UpdateTokenJSON(appInstance app.Application) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req updateTokenRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			jsonError(c, http.StatusBadRequest, "invalid request payload")
			return
		}
		req.ID = strings.TrimSpace(req.ID)
		if req.ID == "" {
			jsonError(c, http.StatusBadRequest, "token id is required")
			return
		}
		name, remark, err := validateTokenMetadata(req.Name, req.Remark)
		if err != nil {
			jsonError(c, http.StatusBadRequest, err.Error())
			return
		}

		ctx := app.NewContext(c, appInstance)
		u := common.GetUserInfo(ctx)
		existing, err := dao.NewQuery(ctx).GetAPITokenByID(u, req.ID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				jsonError(c, http.StatusNotFound, "token not found")
				return
			}
			jsonError(c, http.StatusInternalServerError, err.Error())
			return
		}
		tokenType := existing.EffectiveType()
		if tokenType == defs.TokenTypeJoin {
			jsonError(c, http.StatusBadRequest, "join token cannot be edited")
			return
		}

		isAdmin := u != nil && u.IsAdmin()
		scopes, err := defs.NormalizeAndValidateScopes(tokenType, req.Scopes, isAdmin)
		if err != nil {
			status := http.StatusBadRequest
			if strings.Contains(err.Error(), "admin permission required") {
				status = http.StatusForbidden
			}
			jsonError(c, status, err.Error())
			return
		}

		var perms []defs.APIPermission
		if tokenType == defs.TokenTypeAPI {
			perms = defs.PermissionsForScopes(scopes, isAdmin)
		}

		expiresAt := existing.ExpiresAt
		if req.ClearExpiresAt {
			expiresAt = nil
		} else if req.ExpiresAtMs != nil {
			at := time.UnixMilli(*req.ExpiresAtMs)
			if !at.After(time.Now()) {
				jsonError(c, http.StatusBadRequest, "token expiration must be in the future")
				return
			}
			expiresAt = &at
		}

		updated, err := h.Cache.Update(ctx, u, req.ID, dao.UpdateAPITokenFields{
			Name:        name,
			Remark:      remark,
			Scopes:      scopes,
			Permissions: perms,
			ExpiresAt:   expiresAt,
			UpdatedAt:   time.Now(),
		})
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				jsonError(c, http.StatusNotFound, "token not found")
				return
			}
			jsonError(c, http.StatusInternalServerError, err.Error())
			return
		}

		jsonOK(c, gin.H{
			"info": toTokenDTO(*updated),
		})
	}
}

// RevokeTokenJSON revokes an owned token and invalidates cache.
func (h APITokenHandler) RevokeTokenJSON(appInstance app.Application) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req tokenIDRequest
		if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.ID) == "" {
			jsonError(c, http.StatusBadRequest, "token id is required")
			return
		}
		ctx := app.NewContext(c, appInstance)
		if err := h.Cache.Revoke(ctx, common.GetUserInfo(ctx), strings.TrimSpace(req.ID), time.Now()); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				jsonError(c, http.StatusNotFound, "token not found")
				return
			}
			jsonError(c, http.StatusInternalServerError, err.Error())
			return
		}
		jsonOK(c, gin.H{"ok": true})
	}
}

// RestoreTokenJSON restores a revoked owned token and invalidates cache.
func (h APITokenHandler) RestoreTokenJSON(appInstance app.Application) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req tokenIDRequest
		if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.ID) == "" {
			jsonError(c, http.StatusBadRequest, "token id is required")
			return
		}
		ctx := app.NewContext(c, appInstance)
		if err := h.Cache.Restore(ctx, common.GetUserInfo(ctx), strings.TrimSpace(req.ID), time.Now()); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				jsonError(c, http.StatusNotFound, "token not found")
				return
			}
			jsonError(c, http.StatusInternalServerError, err.Error())
			return
		}
		jsonOK(c, gin.H{"ok": true})
	}
}

// DeleteTokenJSON permanently deletes an owned token and invalidates cache.
func (h APITokenHandler) DeleteTokenJSON(appInstance app.Application) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req tokenIDRequest
		if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.ID) == "" {
			jsonError(c, http.StatusBadRequest, "token id is required")
			return
		}
		ctx := app.NewContext(c, appInstance)
		if err := h.Cache.Delete(ctx, common.GetUserInfo(ctx), strings.TrimSpace(req.ID)); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				jsonError(c, http.StatusNotFound, "token not found")
				return
			}
			jsonError(c, http.StatusInternalServerError, err.Error())
			return
		}
		jsonOK(c, gin.H{"ok": true})
	}
}
