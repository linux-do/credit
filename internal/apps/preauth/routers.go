/*
Copyright 2025 linux.do

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package preauth

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/linux-do/credit/internal/apps/oauth"
	"github.com/linux-do/credit/internal/apps/payment"
	"github.com/linux-do/credit/internal/common"
	"github.com/linux-do/credit/internal/config"
	"github.com/linux-do/credit/internal/db"
	"github.com/linux-do/credit/internal/logger"
	"github.com/linux-do/credit/internal/model"
	"github.com/linux-do/credit/internal/service"
	"github.com/linux-do/credit/internal/util"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// CreatePreAuthRequest 商户创建预授权单请求
type CreatePreAuthRequest struct {
	OrderName       string          `json:"order_name" binding:"required,max=64"`
	MerchantOrderNo *string         `json:"out_trade_no" binding:"omitempty,min=1,max=64"`
	Amount          decimal.Decimal `json:"amount" binding:"required"`
	FreezeMinutes   int             `json:"freeze_minutes"` // 可选，不传则使用系统默认冻结时长
	Remark          string          `json:"remark" binding:"max=255"`
	NotifyURL       string          `json:"notify_url" binding:"omitempty,max=255,url"`
	ReturnURL       string          `json:"return_url" binding:"omitempty,max=255,url"`
}

// CreatePreAuthResponse 商户创建预授权单响应
type CreatePreAuthResponse struct {
	PreAuthNo        string          `json:"preauth_no"`
	OutTradeNo       *string         `json:"out_trade_no,omitempty"`
	OrderName        string          `json:"order_name"`
	FrozenAmount     decimal.Decimal `json:"frozen_amount"`
	FreezeMinutes    int             `json:"freeze_minutes"`
	Status           string          `json:"status"`
	ConfirmExpiresAt time.Time       `json:"confirm_expires_at"`
	ConfirmURL       string          `json:"confirm_url"`
}

// CapturePreAuthRequest 商户核销预授权请求
type CapturePreAuthRequest struct {
	PreAuthNo  string           `json:"preauth_no"`
	OutTradeNo string           `json:"out_trade_no"`
	Amount     *decimal.Decimal `json:"amount"` // 可选，不传则全额实扣；小于冻结金额则部分实扣并自动解冻余款
}

// ReleasePreAuthRequest 商户解冻/撤销预授权请求
type ReleasePreAuthRequest struct {
	PreAuthNo  string `json:"preauth_no"`
	OutTradeNo string `json:"out_trade_no"`
}

// ConfirmPreAuthRequest 用户确认预授权请求
type ConfirmPreAuthRequest struct {
	Token     string `json:"token"`
	PreAuthNo string `json:"preauth_no"`
	PayKey    string `json:"pay_key" binding:"required,max=6"`
}

// ListPreAuthRequest 用户查询预授权列表请求
type ListPreAuthRequest struct {
	Role     string `json:"role"`   // payer | payee | all
	Status   string `json:"status"` // 可选状态筛选
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
}

// PreAuthMerchantInfo 商户信息
type PreAuthMerchantInfo struct {
	AppName     string `json:"app_name"`
	RedirectURI string `json:"redirect_uri"`
}

// GetPreAuthDetailResponse 用户端收银台预授权详情响应
type GetPreAuthDetailResponse struct {
	PreAuth  *model.PreAuthOrder `json:"preauth"`
	Merchant PreAuthMerchantInfo `json:"merchant"`
}

func parsePreAuthID(raw string) (uint64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, errors.New(PreAuthNoInvalid)
	}
	id, err := strconv.ParseUint(trimmed, 10, 64)
	if err != nil || id == 0 {
		return 0, errors.New(PreAuthNoInvalid)
	}
	return id, nil
}

func resolveMerchantPreAuth(tx *gorm.DB, clientID, preAuthNo, outTradeNo string) (*model.PreAuthOrder, error) {
	var order model.PreAuthOrder
	switch {
	case strings.TrimSpace(preAuthNo) != "":
		id, err := parsePreAuthID(preAuthNo)
		if err != nil {
			return nil, err
		}
		if err := tx.Where("id = ? AND client_id = ?", id, clientID).First(&order).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, errors.New(PreAuthNotFound)
			}
			return nil, err
		}
		return &order, nil
	case strings.TrimSpace(outTradeNo) != "":
		if err := tx.Where("merchant_order_no = ? AND client_id = ?", strings.TrimSpace(outTradeNo), clientID).First(&order).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, errors.New(PreAuthNotFound)
			}
			return nil, err
		}
		return &order, nil
	default:
		return nil, errors.New(PreAuthTargetRequired)
	}
}

func buildConfirmURL(confirmToken string) string {
	base := strings.TrimRight(config.Config.App.FrontendURL, "/")
	if base == "" {
		base = "http://localhost:3000"
	}
	return fmt.Sprintf("%s/preauth?token=%s", base, confirmToken)
}

// CreatePreAuth 商户创建预授权冻结单
// @Tags preauth
// @Accept json
// @Produce json
// @Param Authorization header string true "Basic Auth (base64(client_id:client_secret))"
// @Param request body CreatePreAuthRequest true "创建预授权请求"
// @Success 200 {object} util.ResponseAny
// @Router /pay/preauth/create [post]
func CreatePreAuth(c *gin.Context) {
	var req CreatePreAuthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, util.Err(err.Error()))
		return
	}

	if err := util.ValidateAmount(req.Amount); err != nil {
		c.JSON(http.StatusBadRequest, util.Err(err.Error()))
		return
	}

	ctx := c.Request.Context()
	apiKey, _ := util.GetFromContext[*model.MerchantAPIKey](c, payment.APIKeyObjKey)

	var merchantUser model.User
	if err := db.DB(ctx).Where("id = ? AND is_active = ?", apiKey.UserID, true).First(&merchantUser).Error; err != nil {
		c.JSON(http.StatusBadRequest, util.Err(MerchantInfoNotFound))
		return
	}

	freezeMinutes := req.FreezeMinutes
	if freezeMinutes == 0 {
		freezeMinutes = model.GetPreAuthDefaultFreezeMinutes(ctx)
	}
	if freezeMinutes < 0 {
		c.JSON(http.StatusBadRequest, util.Err(PreAuthFreezeInvalid))
		return
	}
	maxFreezeMinutes := model.GetPreAuthMaxFreezeMinutes(ctx)
	if freezeMinutes > maxFreezeMinutes {
		c.JSON(http.StatusBadRequest, util.Err(fmt.Sprintf("%s（上限 %d 分钟）", PreAuthFreezeTooLong, maxFreezeMinutes)))
		return
	}

	confirmExpireMinutes := model.GetPreAuthConfirmExpireMinutes(ctx)
	now := time.Now()
	confirmExpiresAt := now.Add(time.Duration(confirmExpireMinutes) * time.Minute)

	var preAuth model.PreAuthOrder
	if err := db.DB(ctx).Transaction(func(tx *gorm.DB) error {
		// 幂等检查：相同 client_id + out_trade_no
		if req.MerchantOrderNo != nil && *req.MerchantOrderNo != "" {
			var existing model.PreAuthOrder
			err := tx.Where("client_id = ? AND merchant_order_no = ?", apiKey.ClientID, *req.MerchantOrderNo).First(&existing).Error
			if err == nil {
				if existing.Status == model.PreAuthStatusPending &&
					existing.ConfirmExpiresAt.After(now) &&
					existing.FrozenAmount.Equal(req.Amount) &&
					existing.FreezeMinutes == freezeMinutes &&
					existing.OrderName == req.OrderName {
					preAuth = existing
					return nil
				}
				return errors.New(PreAuthRequestConflict)
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}

		preAuth = model.PreAuthOrder{
			OrderName:        req.OrderName,
			MerchantOrderNo:  req.MerchantOrderNo,
			ClientID:         apiKey.ClientID,
			PayerUserID:      0,
			PayeeUserID:      merchantUser.ID,
			FrozenAmount:     req.Amount,
			CapturedAmount:   decimal.Zero,
			ReleasedAmount:   decimal.Zero,
			FreezeMinutes:    freezeMinutes,
			Status:           model.PreAuthStatusPending,
			Remark:           req.Remark,
			NotifyURL:        req.NotifyURL,
			RedirectURI:      req.ReturnURL,
			IsTestMode:       apiKey.TestMode,
			ConfirmExpiresAt: confirmExpiresAt,
		}
		if err := tx.Create(&preAuth).Error; err != nil {
			return err
		}
		preAuth.PreAuthNo = fmt.Sprintf("%018d", preAuth.ID)
		return nil
	}); err != nil {
		if err.Error() == PreAuthRequestConflict {
			c.JSON(http.StatusConflict, util.Err(err.Error()))
			return
		}
		c.JSON(http.StatusInternalServerError, util.Err(err.Error()))
		return
	}

	c.JSON(http.StatusOK, util.OK(CreatePreAuthResponse{
		PreAuthNo:        preAuth.PreAuthNo,
		OutTradeNo:       preAuth.MerchantOrderNo,
		OrderName:        preAuth.OrderName,
		FrozenAmount:     preAuth.FrozenAmount,
		FreezeMinutes:    preAuth.FreezeMinutes,
		Status:           string(preAuth.Status),
		ConfirmExpiresAt: preAuth.ConfirmExpiresAt,
		ConfirmURL:       buildConfirmURL(preAuth.ConfirmToken),
	}))
}

// QueryPreAuth 商户查询预授权单状态
// @Tags preauth
// @Produce json
// @Param Authorization header string true "Basic Auth (base64(client_id:client_secret))"
// @Param preauth_no query string false "预授权单号"
// @Param out_trade_no query string false "商户订单号"
// @Success 200 {object} util.ResponseAny
// @Router /pay/preauth/query [get]
func QueryPreAuth(c *gin.Context) {
	apiKey, _ := util.GetFromContext[*model.MerchantAPIKey](c, payment.APIKeyObjKey)
	preAuthNo := c.Query("preauth_no")
	outTradeNo := c.Query("out_trade_no")

	preAuth, err := resolveMerchantPreAuth(db.DB(c.Request.Context()), apiKey.ClientID, preAuthNo, outTradeNo)
	if err != nil {
		switch err.Error() {
		case PreAuthNotFound:
			c.JSON(http.StatusNotFound, util.Err(err.Error()))
		default:
			c.JSON(http.StatusBadRequest, util.Err(err.Error()))
		}
		return
	}

	c.JSON(http.StatusOK, util.OK(preAuth))
}

// CapturePreAuth 商户核销预授权（支持全额或部分实扣，余款自动解冻退回用户）
// @Tags preauth
// @Accept json
// @Produce json
// @Param Authorization header string true "Basic Auth (base64(client_id:client_secret))"
// @Param request body CapturePreAuthRequest true "核销请求"
// @Success 200 {object} util.ResponseAny
// @Router /pay/preauth/capture [post]
func CapturePreAuth(c *gin.Context) {
	var req CapturePreAuthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, util.Err(err.Error()))
		return
	}

	if req.Amount != nil {
		if err := util.ValidateAmount(*req.Amount); err != nil {
			c.JSON(http.StatusBadRequest, util.Err(err.Error()))
			return
		}
	}

	ctx := c.Request.Context()
	apiKey, _ := util.GetFromContext[*model.MerchantAPIKey](c, payment.APIKeyObjKey)

	var updatedPreAuth *model.PreAuthOrder
	var createdOrder *model.Order

	if err := db.DB(ctx).Transaction(func(tx *gorm.DB) error {
		target, err := resolveMerchantPreAuth(tx, apiKey.ClientID, req.PreAuthNo, req.OutTradeNo)
		if err != nil {
			return err
		}

		captureAmount := target.FrozenAmount
		if req.Amount != nil {
			captureAmount = *req.Amount
		}

		var merchantUser model.User
		if err := tx.Where("id = ? AND is_active = ?", apiKey.UserID, true).First(&merchantUser).Error; err != nil {
			return errors.New(MerchantInfoNotFound)
		}

		var merchantPayConfig model.UserPayConfig
		if err := merchantPayConfig.GetByPayScore(tx, merchantUser.PayScore); err != nil {
			return errors.New(PayConfigNotFound)
		}

		settleAt := model.GetRandomSettleAt(ctx)
		pa, ord, err := service.CapturePreAuthInTx(tx, target.ID, apiKey.ClientID, captureAmount, &merchantPayConfig, settleAt, time.Now())
		if err != nil {
			return err
		}
		updatedPreAuth = pa
		createdOrder = ord
		return nil
	}); err != nil {
		switch err.Error() {
		case PreAuthNotFound:
			c.JSON(http.StatusNotFound, util.Err(err.Error()))
		case service.PreAuthStatusInvalid, service.PreAuthFreezeExpired, service.PreAuthCaptureAmountExceed,
			PreAuthNoInvalid, PreAuthTargetRequired:
			c.JSON(http.StatusBadRequest, util.Err(err.Error()))
		default:
			c.JSON(http.StatusInternalServerError, util.Err(err.Error()))
		}
		return
	}

	if err := service.EnqueueMerchantPreAuthNotify(updatedPreAuth.ID, updatedPreAuth.ClientID, string(model.PreAuthStatusCaptured)); err != nil {
		logger.ErrorF(ctx, "下发预授权核销回调失败: preauth_id=%d, err=%v", updatedPreAuth.ID, err)
	}

	c.JSON(http.StatusOK, util.OK(gin.H{
		"preauth":  updatedPreAuth,
		"trade_no": strconv.FormatUint(createdOrder.ID, 10),
	}))
}

// ReleasePreAuth 商户主动解冻或取消预授权单
// @Tags preauth
// @Accept json
// @Produce json
// @Param Authorization header string true "Basic Auth (base64(client_id:client_secret))"
// @Param request body ReleasePreAuthRequest true "解冻请求"
// @Success 200 {object} util.ResponseAny
// @Router /pay/preauth/release [post]
func ReleasePreAuth(c *gin.Context) {
	var req ReleasePreAuthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, util.Err(err.Error()))
		return
	}

	ctx := c.Request.Context()
	apiKey, _ := util.GetFromContext[*model.MerchantAPIKey](c, payment.APIKeyObjKey)

	var updatedPreAuth *model.PreAuthOrder
	if err := db.DB(ctx).Transaction(func(tx *gorm.DB) error {
		target, err := resolveMerchantPreAuth(tx, apiKey.ClientID, req.PreAuthNo, req.OutTradeNo)
		if err != nil {
			return err
		}
		pa, err := service.ReleasePreAuthInTx(tx, target.ID, apiKey.ClientID, time.Now())
		if err != nil {
			return err
		}
		updatedPreAuth = pa
		return nil
	}); err != nil {
		switch err.Error() {
		case PreAuthNotFound:
			c.JSON(http.StatusNotFound, util.Err(err.Error()))
		case service.PreAuthStatusInvalid, PreAuthNoInvalid, PreAuthTargetRequired:
			c.JSON(http.StatusBadRequest, util.Err(err.Error()))
		default:
			c.JSON(http.StatusInternalServerError, util.Err(err.Error()))
		}
		return
	}

	if updatedPreAuth.Status == model.PreAuthStatusReleased {
		if err := service.EnqueueMerchantPreAuthNotify(updatedPreAuth.ID, updatedPreAuth.ClientID, string(model.PreAuthStatusReleased)); err != nil {
			logger.ErrorF(ctx, "下发预授权解冻回调失败: preauth_id=%d, err=%v", updatedPreAuth.ID, err)
		}
	}

	c.JSON(http.StatusOK, util.OK(updatedPreAuth))
}

// GetPreAuthPageDetails 用户端收银台获取预授权详情
// @Tags preauth
// @Produce json
// @Param preauth_no query string true "预授权单号"
// @Success 200 {object} util.ResponseAny
// @Router /api/v1/preauth/order [get]
func GetPreAuthPageDetails(c *gin.Context) {
	token := strings.TrimSpace(c.Query("token"))
	preAuthNo := strings.TrimSpace(c.Query("preauth_no"))
	if token == "" && preAuthNo == "" {
		c.JSON(http.StatusBadRequest, util.Err(PreAuthNoInvalid))
		return
	}

	var preAuthID uint64
	if token == "" {
		id, err := parsePreAuthID(preAuthNo)
		if err != nil {
			c.JSON(http.StatusBadRequest, util.Err(err.Error()))
			return
		}
		preAuthID = id
	}

	ctx := c.Request.Context()
	currentUser, _ := util.GetFromContext[*model.User](c, oauth.UserObjKey)

	var preAuth model.PreAuthOrder
	var apiKey model.MerchantAPIKey
	now := time.Now()

	if err := db.DB(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.
			Select("pre_auth_orders.*, payee_user.username as payee_username").
			Joins("LEFT JOIN users as payee_user ON pre_auth_orders.payee_user_id = payee_user.id")
		if token != "" {
			q = q.Where("pre_auth_orders.confirm_token = ?", token)
		} else {
			// 按明文单号查询仅限已绑定的付款方或收款方，防止遍历未认领的 pending 单
			q = q.Where("pre_auth_orders.id = ? AND (pre_auth_orders.payer_user_id = ? OR pre_auth_orders.payee_user_id = ?)", preAuthID, currentUser.ID, currentUser.ID)
		}
		if err := q.First(&preAuth).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New(service.PreAuthNotFound)
			}
			return err
		}

		if err := apiKey.GetByClientID(tx, preAuth.ClientID); err != nil {
			return errors.New(MerchantInfoNotFound)
		}

		if err := service.ValidateTestModePayment(currentUser.ID, preAuth.PayeeUserID, preAuth.IsTestMode); err != nil {
			return err
		}

		if preAuth.Status == model.PreAuthStatusPending {
			if !preAuth.ConfirmExpiresAt.After(now) {
				return errors.New(service.PreAuthConfirmExpired)
			}
			if preAuth.PayerUserID == 0 {
				if err := tx.Model(&model.PreAuthOrder{}).
					Where("id = ? AND status = ? AND payer_user_id = 0", preAuth.ID, model.PreAuthStatusPending).
					Update("payer_user_id", currentUser.ID).Error; err != nil {
					return err
				}
				preAuth.PayerUserID = currentUser.ID
			} else if preAuth.PayerUserID != currentUser.ID {
				return errors.New(service.PreAuthPayerMismatch)
			}
		} else if preAuth.PayerUserID != currentUser.ID && preAuth.PayeeUserID != currentUser.ID {
			return errors.New(service.PreAuthPayerMismatch)
		}

		preAuth.PayerUsername = currentUser.Username
		return nil
	}); err != nil {
		switch err.Error() {
		case service.PreAuthNotFound:
			c.JSON(http.StatusNotFound, util.Err(err.Error()))
		case service.PreAuthPayerMismatch, common.CannotPaySelf, common.TestModeCannotProcessOrder:
			c.JSON(http.StatusForbidden, util.Err(err.Error()))
		case service.PreAuthConfirmExpired:
			c.JSON(http.StatusBadRequest, util.Err(err.Error()))
		default:
			c.JSON(http.StatusInternalServerError, util.Err(err.Error()))
		}
		return
	}

	redirectURI := cmp.Or(preAuth.RedirectURI, apiKey.RedirectURI)
	c.JSON(http.StatusOK, util.OK(GetPreAuthDetailResponse{
		PreAuth: &preAuth,
		Merchant: PreAuthMerchantInfo{
			AppName:     apiKey.AppName,
			RedirectURI: redirectURI,
		},
	}))
}

// ConfirmPreAuth 用户输入支付密码确认冻结余额
// @Tags preauth
// @Accept json
// @Produce json
// @Param request body ConfirmPreAuthRequest true "确认预授权请求"
// @Success 200 {object} util.ResponseAny
// @Router /api/v1/preauth/confirm [post]
func ConfirmPreAuth(c *gin.Context) {
	var req ConfirmPreAuthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, util.Err(err.Error()))
		return
	}

	token := strings.TrimSpace(req.Token)
	preAuthNo := strings.TrimSpace(req.PreAuthNo)
	if token == "" && preAuthNo == "" {
		c.JSON(http.StatusBadRequest, util.Err(PreAuthNoInvalid))
		return
	}

	ctx := c.Request.Context()
	currentUser, _ := util.GetFromContext[*model.User](c, oauth.UserObjKey)

	if !currentUser.VerifyPayKey(req.PayKey) {
		c.JSON(http.StatusBadRequest, util.Err(common.PayKeyIncorrect))
		return
	}

	var updatedPreAuth *model.PreAuthOrder
	if err := db.DB(ctx).Transaction(func(tx *gorm.DB) error {
		var targetID uint64
		if token != "" {
			var found model.PreAuthOrder
			if err := tx.Select("id").Where("confirm_token = ?", token).First(&found).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return errors.New(service.PreAuthNotFound)
				}
				return err
			}
			targetID = found.ID
		} else {
			id, err := parsePreAuthID(preAuthNo)
			if err != nil {
				return err
			}
			targetID = id
		}

		var payerPayConfig model.UserPayConfig
		if err := payerPayConfig.GetByPayScore(tx, currentUser.PayScore); err != nil {
			return errors.New(PayConfigNotFound)
		}

		pa, err := service.ConfirmPreAuthInTx(tx, targetID, currentUser, &payerPayConfig, time.Now())
		if err != nil {
			return err
		}
		updatedPreAuth = pa
		return nil
	}); err != nil {
		switch err.Error() {
		case service.PreAuthNotFound:
			c.JSON(http.StatusNotFound, util.Err(err.Error()))
		case service.PreAuthPayerMismatch, common.CannotPaySelf, common.TestModeCannotProcessOrder:
			c.JSON(http.StatusForbidden, util.Err(err.Error()))
		case common.InsufficientBalance, common.DailyLimitExceeded, service.PreAuthStatusInvalid, service.PreAuthConfirmExpired:
			c.JSON(http.StatusBadRequest, util.Err(err.Error()))
		default:
			c.JSON(http.StatusInternalServerError, util.Err(err.Error()))
		}
		return
	}

	if err := service.EnqueueMerchantPreAuthNotify(updatedPreAuth.ID, updatedPreAuth.ClientID, string(model.PreAuthStatusFrozen)); err != nil {
		logger.ErrorF(ctx, "下发预授权冻结回调失败: preauth_id=%d, err=%v", updatedPreAuth.ID, err)
	}

	c.JSON(http.StatusOK, util.OK(updatedPreAuth))
}

// ListPreAuths 查询当前用户的预授权记录
// @Tags preauth
// @Accept json
// @Produce json
// @Param request body ListPreAuthRequest true "查询参数"
// @Success 200 {object} util.ResponseAny
// @Router /api/v1/preauth/list [post]
func ListPreAuths(c *gin.Context) {
	var req ListPreAuthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, util.Err(err.Error()))
		return
	}

	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 || req.PageSize > 100 {
		req.PageSize = 20
	}

	ctx := c.Request.Context()
	currentUser, _ := util.GetFromContext[*model.User](c, oauth.UserObjKey)

	query := db.DB(ctx).Model(&model.PreAuthOrder{})
	switch req.Role {
	case "payer":
		query = query.Where("pre_auth_orders.payer_user_id = ?", currentUser.ID)
	case "payee":
		query = query.Where("pre_auth_orders.payee_user_id = ?", currentUser.ID)
	default:
		query = query.Where("pre_auth_orders.payer_user_id = ? OR pre_auth_orders.payee_user_id = ?", currentUser.ID, currentUser.ID)
	}

	if req.Status != "" {
		query = query.Where("pre_auth_orders.status = ?", req.Status)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, util.Err(err.Error()))
		return
	}

	var items []model.PreAuthOrder
	if err := query.
		Select("pre_auth_orders.*, payer_user.username as payer_username, payee_user.username as payee_username").
		Joins("LEFT JOIN users as payer_user ON pre_auth_orders.payer_user_id = payer_user.id").
		Joins("LEFT JOIN users as payee_user ON pre_auth_orders.payee_user_id = payee_user.id").
		Order("pre_auth_orders.created_at DESC").
		Offset((req.Page - 1) * req.PageSize).
		Limit(req.PageSize).
		Find(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, util.Err(err.Error()))
		return
	}

	c.JSON(http.StatusOK, util.OK(gin.H{
		"total":     total,
		"page":      req.Page,
		"page_size": req.PageSize,
		"items":     items,
	}))
}
