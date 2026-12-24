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
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/hibiken/asynq"
	"github.com/linux-do/credit/internal/apps/payment"
	"github.com/linux-do/credit/internal/config"
	"github.com/linux-do/credit/internal/db"
	"github.com/linux-do/credit/internal/logger"
	"github.com/linux-do/credit/internal/model"
	"github.com/linux-do/credit/internal/service"
	"github.com/linux-do/credit/internal/util"
	"gorm.io/gorm"
)

// HandleExpirePreAuthOrders 处理过期的预授权单：
// 1. 超时未确认的 pending 预授权单直接置为 expired
// 2. 冻结期满的 frozen 预授权单自动解冻退回用户可用余额，并置为 expired
func HandleExpirePreAuthOrders(ctx context.Context, _ *asynq.Task) error {
	now := time.Now()

	pendingCount, err := model.ExpirePendingPreAuthOrders(ctx, now)
	if err != nil {
		logger.ErrorF(ctx, "过期 pending 预授权单失败: %v", err)
		return err
	}
	if pendingCount > 0 {
		logger.InfoF(ctx, "已将 %d 笔超期未确认的预授权单置为 expired", pendingCount)
	}

	const batchSize = 200
	totalReleased := 0

	for {
		dueOrders, err := model.GetExpiredFrozenPreAuthOrders(ctx, now, batchSize)
		if err != nil {
			logger.ErrorF(ctx, "查询到期冻结预授权单失败: %v", err)
			return err
		}
		if len(dueOrders) == 0 {
			break
		}

		for _, item := range dueOrders {
			var expiredOrder *model.PreAuthOrder
			if err := db.DB(ctx).Transaction(func(tx *gorm.DB) error {
				pa, err := service.ExpireFrozenPreAuthInTx(tx, item.ID, now)
				if err != nil {
					return err
				}
				expiredOrder = pa
				return nil
			}); err != nil {
				logger.ErrorF(ctx, "自动解冻过期预授权单[ID:%d]失败: %v", item.ID, err)
				continue
			}

			totalReleased++
			if expiredOrder != nil {
				if err := service.EnqueueMerchantPreAuthNotify(expiredOrder.ID, expiredOrder.ClientID, string(model.PreAuthStatusExpired)); err != nil {
					logger.ErrorF(ctx, "下发预授权到期解冻回调失败: preauth_id=%d, err=%v", expiredOrder.ID, err)
				}
			}
		}

		if len(dueOrders) < batchSize {
			break
		}
	}

	if totalReleased > 0 {
		logger.InfoF(ctx, "预授权到期自动解冻完成，共解冻 %d 笔", totalReleased)
	}
	return nil
}

// HandleMerchantPreAuthNotify 发送商户预授权状态变更回调
func HandleMerchantPreAuthNotify(ctx context.Context, t *asynq.Task) error {
	var payload struct {
		PreAuthID uint64 `json:"preauth_id"`
		ClientID  string `json:"client_id"`
		Event     string `json:"event"`
	}
	if err := json.Unmarshal(t.Payload(), &payload); err != nil {
		return fmt.Errorf("解析预授权回调参数失败: %w", err)
	}

	var preAuth model.PreAuthOrder
	if err := db.DB(ctx).Where("id = ?", payload.PreAuthID).First(&preAuth).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return fmt.Errorf("查询预授权单失败: %w", err)
	}

	var apiKey model.MerchantAPIKey
	if err := apiKey.GetByClientID(db.DB(ctx), payload.ClientID); err != nil {
		return fmt.Errorf("查询商户信息失败: %w", err)
	}

	callbackURL := cmp.Or(preAuth.NotifyURL, apiKey.NotifyURL)
	if callbackURL == "" {
		return nil
	}
	if config.Config.App.IsProduction() && util.IsLocalhost(callbackURL) {
		return nil
	}

	signParams := map[string]string{
		"pid":             payload.ClientID,
		"preauth_no":      preAuth.PreAuthNo,
		"out_trade_no":    util.DerefString(preAuth.MerchantOrderNo),
		"event":           payload.Event,
		"status":          string(preAuth.Status),
		"frozen_amount":   preAuth.FrozenAmount.Truncate(2).StringFixed(2),
		"captured_amount": preAuth.CapturedAmount.Truncate(2).StringFixed(2),
		"released_amount": preAuth.ReleasedAmount.Truncate(2).StringFixed(2),
	}
	if preAuth.OrderID != nil {
		signParams["trade_no"] = strconv.FormatUint(*preAuth.OrderID, 10)
	}
	sign := payment.GenerateSignature(signParams, apiKey.ClientSecret, true)
	signParams["sign"] = sign

	bodyBytes, err := json.Marshal(signParams)
	if err != nil {
		return err
	}

	headers := map[string]string{
		"User-Agent":   "LinuxDo-Credit/1.0",
		"Content-Type": "application/json",
	}
	resp, err := util.Request(ctx, http.MethodPost, callbackURL, bytes.NewReader(bodyBytes), headers, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("预授权回调返回异常状态码: %d", resp.StatusCode)
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("读取预授权回调响应失败: %w", err)
	}
	if strings.TrimSpace(strings.ToLower(string(respBody))) != "success" {
		return fmt.Errorf("预授权回调返回非成功响应: %s", string(respBody))
	}

	logger.InfoF(ctx, "商户预授权回调成功: preauth_id=%d, event=%s", preAuth.ID, payload.Event)
	return nil
}
