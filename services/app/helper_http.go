//go:build !frpp_agent

package app

import (
	"errors"

	"github.com/VaalaCat/frp-panel/common"
	"github.com/VaalaCat/frp-panel/defs"
	"github.com/VaalaCat/frp-panel/pb"
	"github.com/VaalaCat/frp-panel/utils/logger"
	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

func (c *Context) GetGinCtx() *gin.Context {
	return c.Context.(*gin.Context)
}

func Wrapper[T common.ReqType, U common.RespType](appInstance Application, handler func(*Context, *T) (*U, error)) func(c *gin.Context) {
	return func(c *gin.Context) {
		req, err := common.GetProtoRequest[T](c)
		if err != nil {
			failRequest(c, pb.RespCode_RESP_CODE_INVALID, err)
			return
		}

		resp, err := handler(NewContext(c, appInstance), req)
		if err != nil {
			// 出错时只回传错误码和文案，handler 随错误返回的响应体不会发给页面。
			failRequest(c, respCodeOf(err), err)
			return
		}

		common.OKResp(c, resp)
	}
}

// failRequest 回传错误，并按 Trace ID 记一行日志，用户报来的 Trace ID 能在日志里找到原因。
func failRequest(c *gin.Context, code pb.RespCode, err error) {
	logger.Logger(c).WithError(err).WithFields(logrus.Fields{
		"trace_id": c.GetString(defs.TraceIDKey),
		"path":     c.Request.URL.Path,
		"code":     code.String(),
	}).Warn("request failed")
	common.ErrResp(c, &pb.CommonResponse{
		Status: &pb.Status{Code: code, Message: err.Error()},
	}, err.Error())
}

// respCodeOf 取错误携带的响应码；记录不存在归为 NOT_FOUND，其余为 INVALID。
func respCodeOf(err error) pb.RespCode {
	var respErr *RespError
	if errors.As(err, &respErr) {
		return respErr.Code
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return pb.RespCode_RESP_CODE_NOT_FOUND
	}
	return pb.RespCode_RESP_CODE_INVALID
}
