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

package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"github.com/linux-do/credit/internal/common"
	"github.com/linux-do/credit/internal/model"
	"github.com/linux-do/credit/internal/task"
	"github.com/linux-do/credit/internal/task/scheduler"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	PreAuthNotFound            = "预授权单不存在"
	PreAuthStatusInvalid       = "预授权单状态不允许此操作"
	PreAuthConfirmExpired      = "预授权单已过确认期限"
	PreAuthFreezeExpired       = "预授权冻结已到期"
	PreAuthPayerMismatch       = "无权操作此预授权单"
	PreAuthCaptureAmountExceed = "实扣金额不能大于冻结金额"
	PreAuthFrozenInsufficient  = "冻结余额不足"
)

func lockForUpdate(tx *gorm.DB) *gorm.DB {
	if tx.Dialector != nil && tx.Dialector.Name() == "postgres" {
		return tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "NOWAIT"})
	}
	return tx
}

// FreezeBalance 原子将资金从可用余额转入冻结余额
func FreezeBalance(tx *gorm.DB, userID int64, amount decimal.Decimal) error {
	if !amount.GreaterThan(decimal.Zero) {
		return errors.New(common.AmountMustBeGreaterThanZero)
	}
	result := tx.Model(&model.User{}).
		Where("id = ? AND available_balance >= ?", userID, amount).
		UpdateColumns(map[string]interface{}{
			"available_balance": gorm.Expr("available_balance - ?", amount),
			"frozen_balance":    gorm.Expr("frozen_balance + ?", amount),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New(common.InsufficientBalance)
	}
	return nil
}

// UnfreezeBalance 原子将资金从冻结余额退回可用余额
func UnfreezeBalance(tx *gorm.DB, userID int64, amount decimal.Decimal) error {
	if !amount.GreaterThan(decimal.Zero) {
		return errors.New(common.AmountMustBeGreaterThanZero)
	}
	result := tx.Model(&model.User{}).
		Where("id = ? AND frozen_balance >= ?", userID, amount).
		UpdateColumns(map[string]interface{}{
			"frozen_balance":    gorm.Expr("frozen_balance - ?", amount),
			"available_balance": gorm.Expr("available_balance + ?", amount),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New(PreAuthFrozenInsufficient)
	}
	return nil
}

// CaptureFrozenBalance 从冻结余额中核销实扣金额，并将未扣余款自动退回可用余额
func CaptureFrozenBalance(tx *gorm.DB, userID int64, frozenAmount, captureAmount decimal.Decimal) error {
	if !captureAmount.GreaterThan(decimal.Zero) {
		return errors.New(common.AmountMustBeGreaterThanZero)
	}
	if captureAmount.GreaterThan(frozenAmount) {
		return errors.New(PreAuthCaptureAmountExceed)
	}

	releaseAmount := frozenAmount.Sub(captureAmount)
	updates := map[string]interface{}{
		"frozen_balance": gorm.Expr("frozen_balance - ?", frozenAmount),
		"total_payment":  gorm.Expr("total_payment + ?", captureAmount),
		"pay_score":      gorm.Expr("pay_score + ?", captureAmount.Round(0).IntPart()),
	}
	if releaseAmount.GreaterThan(decimal.Zero) {
		updates["available_balance"] = gorm.Expr("available_balance + ?", releaseAmount)
	}

	result := tx.Model(&model.User{}).
		Where("id = ? AND frozen_balance >= ?", userID, frozenAmount).
		UpdateColumns(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New(PreAuthFrozenInsufficient)
	}
	return nil
}

// ConfirmPreAuthInTx 用户在事务中确认预授权并冻结余额
func ConfirmPreAuthInTx(
	tx *gorm.DB,
	preAuthID uint64,
	payer *model.User,
	payerPayConfig *model.UserPayConfig,
	now time.Time,
) (*model.PreAuthOrder, error) {
	var preAuth model.PreAuthOrder
	if err := lockForUpdate(tx).
		Where("id = ?", preAuthID).
		First(&preAuth).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New(PreAuthNotFound)
		}
		return nil, err
	}

	if preAuth.Status != model.PreAuthStatusPending {
		return nil, errors.New(PreAuthStatusInvalid)
	}
	if !preAuth.ConfirmExpiresAt.After(now) {
		return nil, errors.New(PreAuthConfirmExpired)
	}
	if preAuth.PayerUserID != 0 && preAuth.PayerUserID != payer.ID {
		return nil, errors.New(PreAuthPayerMismatch)
	}
	if err := ValidateTestModePayment(payer.ID, preAuth.PayeeUserID, preAuth.IsTestMode); err != nil {
		return nil, err
	}

	if !preAuth.IsTestMode {
		if payerPayConfig != nil && payerPayConfig.DailyLimit != nil && *payerPayConfig.DailyLimit > 0 {
			if tx.Dialector != nil && tx.Dialector.Name() == "postgres" {
				if err := CheckDailyLimit(tx, payer.ID, preAuth.FrozenAmount, payerPayConfig.DailyLimit); err != nil {
					return nil, err
				}
			} else {
				todayUsed, err := GetTodayUsedAmount(tx, payer.ID)
				if err != nil {
					return nil, err
				}
				if todayUsed.Add(preAuth.FrozenAmount).GreaterThan(decimal.NewFromInt(*payerPayConfig.DailyLimit)) {
					return nil, errors.New(common.DailyLimitExceeded)
				}
			}
		}

		if err := FreezeBalance(tx, payer.ID, preAuth.FrozenAmount); err != nil {
			return nil, err
		}
	}

	freezeExpiresAt := now.Add(time.Duration(preAuth.FreezeMinutes) * time.Minute)
	preAuth.PayerUserID = payer.ID
	preAuth.Status = model.PreAuthStatusFrozen
	preAuth.FrozenAt = &now
	preAuth.FreezeExpiresAt = &freezeExpiresAt

	if err := tx.Save(&preAuth).Error; err != nil {
		return nil, err
	}
	preAuth.PreAuthNo = fmt.Sprintf("%018d", preAuth.ID)
	return &preAuth, nil
}

// CapturePreAuthInTx 商户在事务中核销预授权（支持全额或部分实扣，余款自动退回用户可用余额）
func CapturePreAuthInTx(
	tx *gorm.DB,
	preAuthID uint64,
	clientID string,
	captureAmount decimal.Decimal,
	merchantPayConfig *model.UserPayConfig,
	settleAt time.Time,
	now time.Time,
) (*model.PreAuthOrder, *model.Order, error) {
	if !captureAmount.GreaterThan(decimal.Zero) {
		return nil, nil, errors.New(common.AmountMustBeGreaterThanZero)
	}

	var preAuth model.PreAuthOrder
	if err := lockForUpdate(tx).
		Where("id = ? AND client_id = ?", preAuthID, clientID).
		First(&preAuth).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, errors.New(PreAuthNotFound)
		}
		return nil, nil, err
	}

	if preAuth.Status != model.PreAuthStatusFrozen {
		return nil, nil, errors.New(PreAuthStatusInvalid)
	}
	if preAuth.FreezeExpiresAt != nil && !preAuth.FreezeExpiresAt.After(now) {
		return nil, nil, errors.New(PreAuthFreezeExpired)
	}
	if captureAmount.GreaterThan(preAuth.FrozenAmount) {
		return nil, nil, errors.New(PreAuthCaptureAmountExceed)
	}

	releaseAmount := preAuth.FrozenAmount.Sub(captureAmount)

	feeRate := decimal.Zero
	scoreRate := decimal.Zero
	if merchantPayConfig != nil {
		feeRate = merchantPayConfig.FeeRate
		scoreRate = merchantPayConfig.ScoreRate
	}
	_, merchantAmount, feePercent := CalculateFee(captureAmount, feeRate)

	orderType := model.OrderTypePreAuth
	orderRemark := preAuth.Remark
	if preAuth.IsTestMode {
		orderType = model.OrderTypeTest
		orderRemark = common.TestModeOrderRemark
	} else {
		feeRemark := fmt.Sprintf("[系统]: 预授权核销，收取商家%d%%手续费", feePercent)
		if orderRemark != "" {
			orderRemark = orderRemark + " " + feeRemark
		} else {
			orderRemark = feeRemark
		}
	}

	order := &model.Order{
		OrderName:       preAuth.OrderName,
		MerchantOrderNo: preAuth.MerchantOrderNo,
		ClientID:        preAuth.ClientID,
		PayerUserID:     preAuth.PayerUserID,
		PayeeUserID:     preAuth.PayeeUserID,
		Amount:          captureAmount,
		Status:          model.OrderStatusSuccess,
		Type:            orderType,
		Remark:          orderRemark,
		PaymentType:     common.PayTypeLDCPay,
		RedirectURI:     preAuth.RedirectURI,
		NotifyURL:       preAuth.NotifyURL,
		TradeTime:       now,
		ExpiresAt:       now,
	}
	if err := tx.Create(order).Error; err != nil {
		return nil, nil, err
	}
	order.OrderNo = fmt.Sprintf("%018d", order.ID)

	if !preAuth.IsTestMode {
		if err := CaptureFrozenBalance(tx, preAuth.PayerUserID, preAuth.FrozenAmount, captureAmount); err != nil {
			return nil, nil, err
		}

		merchantScoreIncrease := captureAmount.Mul(scoreRate).Round(0).IntPart()
		if err := UpdateBalance(tx, BalanceUpdateOptions{
			UserID:        preAuth.PayeeUserID,
			Amount:        merchantAmount,
			Operation:     BalanceAdd,
			ScoreChange:   merchantScoreIncrease,
			TotalField:    "total_receive",
			CheckBalance:  false,
			AsyncTransfer: true,
		}); err != nil {
			return nil, nil, err
		}

		orderTransfer := model.OrderTransfer{
			OrderID:     order.ID,
			PayeeUserID: preAuth.PayeeUserID,
			Amount:      merchantAmount,
			Status:      model.OrderTransferStatusPending,
			TransferAt:  settleAt,
		}
		if err := tx.Create(&orderTransfer).Error; err != nil {
			return nil, nil, err
		}
	}

	preAuth.Status = model.PreAuthStatusCaptured
	preAuth.CapturedAmount = captureAmount
	preAuth.ReleasedAmount = releaseAmount
	preAuth.OrderID = &order.ID
	preAuth.CapturedAt = &now
	if releaseAmount.GreaterThan(decimal.Zero) {
		preAuth.ReleasedAt = &now
	}

	if err := tx.Save(&preAuth).Error; err != nil {
		return nil, nil, err
	}
	preAuth.PreAuthNo = fmt.Sprintf("%018d", preAuth.ID)
	return &preAuth, order, nil
}

// ReleasePreAuthInTx 商户主动解冻或取消预授权单
func ReleasePreAuthInTx(tx *gorm.DB, preAuthID uint64, clientID string, now time.Time) (*model.PreAuthOrder, error) {
	var preAuth model.PreAuthOrder
	if err := lockForUpdate(tx).
		Where("id = ? AND client_id = ?", preAuthID, clientID).
		First(&preAuth).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New(PreAuthNotFound)
		}
		return nil, err
	}

	switch preAuth.Status {
	case model.PreAuthStatusPending:
		preAuth.Status = model.PreAuthStatusCancelled
		preAuth.ReleasedAt = &now
	case model.PreAuthStatusFrozen:
		if !preAuth.IsTestMode {
			if err := UnfreezeBalance(tx, preAuth.PayerUserID, preAuth.FrozenAmount); err != nil {
				return nil, err
			}
		}
		preAuth.Status = model.PreAuthStatusReleased
		preAuth.ReleasedAmount = preAuth.FrozenAmount
		preAuth.ReleasedAt = &now
	default:
		return nil, errors.New(PreAuthStatusInvalid)
	}

	if err := tx.Save(&preAuth).Error; err != nil {
		return nil, err
	}
	preAuth.PreAuthNo = fmt.Sprintf("%018d", preAuth.ID)
	return &preAuth, nil
}

// ExpireFrozenPreAuthInTx 到期自动解冻单笔已超期的冻结中预授权单
func ExpireFrozenPreAuthInTx(tx *gorm.DB, preAuthID uint64, now time.Time) (*model.PreAuthOrder, error) {
	var preAuth model.PreAuthOrder
	if err := lockForUpdate(tx).
		Where("id = ? AND status = ?", preAuthID, model.PreAuthStatusFrozen).
		First(&preAuth).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New(PreAuthNotFound)
		}
		return nil, err
	}

	if preAuth.FreezeExpiresAt == nil || preAuth.FreezeExpiresAt.After(now) {
		return nil, errors.New(PreAuthStatusInvalid)
	}

	if !preAuth.IsTestMode {
		if err := UnfreezeBalance(tx, preAuth.PayerUserID, preAuth.FrozenAmount); err != nil {
			return nil, err
		}
	}

	preAuth.Status = model.PreAuthStatusExpired
	preAuth.ReleasedAmount = preAuth.FrozenAmount
	preAuth.ReleasedAt = &now

	if err := tx.Save(&preAuth).Error; err != nil {
		return nil, err
	}
	preAuth.PreAuthNo = fmt.Sprintf("%018d", preAuth.ID)
	return &preAuth, nil
}

// EnqueueMerchantPreAuthNotify 下发商户预授权状态变更回调任务
func EnqueueMerchantPreAuthNotify(preAuthID uint64, clientID string, event string) error {
	if scheduler.AsynqClient == nil {
		return nil
	}
	notifyPayload, _ := json.Marshal(map[string]interface{}{
		"preauth_id": preAuthID,
		"client_id":  clientID,
		"event":      event,
	})
	if _, err := scheduler.AsynqClient.Enqueue(
		asynq.NewTask(task.MerchantPreAuthNotifyTask, notifyPayload),
		asynq.Queue(task.QueueWebhook),
		asynq.MaxRetry(10),
		asynq.Timeout(30*time.Second),
	); err != nil {
		return fmt.Errorf("下发商户预授权回调任务失败: %w", err)
	}
	return nil
}
