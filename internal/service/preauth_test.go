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
	"fmt"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/linux-do/credit/internal/common"
	"github.com/linux-do/credit/internal/model"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func setupPreAuthTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite db failed: %v", err)
	}
	if err := db.AutoMigrate(
		&model.User{},
		&model.Order{},
		&model.OrderTransfer{},
		&model.PreAuthOrder{},
	); err != nil {
		t.Fatalf("auto migrate failed: %v", err)
	}
	return db
}

func seedTestUsers(t *testing.T, db *gorm.DB, payerBalance string) (*model.User, *model.User) {
	t.Helper()
	payer := &model.User{
		ID:               1001,
		Username:         "payer_user",
		Nickname:         "Payer",
		SignKey:          "payer_sign_key_1234567890",
		AvailableBalance: decimal.RequireFromString(payerBalance),
		PendingBalance:   decimal.Zero,
		FrozenBalance:    decimal.Zero,
		IsActive:         true,
	}
	merchant := &model.User{
		ID:               2001,
		Username:         "merchant_user",
		Nickname:         "Merchant",
		SignKey:          "merchant_sign_key_1234567890",
		AvailableBalance: decimal.Zero,
		PendingBalance:   decimal.Zero,
		FrozenBalance:    decimal.Zero,
		IsActive:         true,
	}
	if err := db.Create(payer).Error; err != nil {
		t.Fatalf("create payer failed: %v", err)
	}
	if err := db.Create(merchant).Error; err != nil {
		t.Fatalf("create merchant failed: %v", err)
	}
	return payer, merchant
}

func seedPendingPreAuth(t *testing.T, db *gorm.DB, id uint64, merchantID int64, amount string, freezeMinutes int, confirmExpiresAt time.Time) *model.PreAuthOrder {
	t.Helper()
	pa := &model.PreAuthOrder{
		ID:               id,
		OrderName:        "押金预授权",
		ClientID:         "client_test_001",
		PayeeUserID:      merchantID,
		FrozenAmount:     decimal.RequireFromString(amount),
		CapturedAmount:   decimal.Zero,
		ReleasedAmount:   decimal.Zero,
		FreezeMinutes:    freezeMinutes,
		Status:           model.PreAuthStatusPending,
		ConfirmExpiresAt: confirmExpiresAt,
	}
	if err := db.Create(pa).Error; err != nil {
		t.Fatalf("create preauth failed: %v", err)
	}
	return pa
}

func TestPreAuthFreezeAndPartialCapture(t *testing.T) {
	db := setupPreAuthTestDB(t)
	payer, merchant := seedTestUsers(t, db, "150.00")
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)

	pa := seedPendingPreAuth(t, db, 100001, merchant.ID, "100.00", 60, now.Add(15*time.Minute))

	// 1. 用户确认冻结 100 LDC（60 分钟）
	frozenPA, err := ConfirmPreAuthInTx(db, pa.ID, payer, nil, now)
	if err != nil {
		t.Fatalf("ConfirmPreAuthInTx failed: %v", err)
	}
	if frozenPA.Status != model.PreAuthStatusFrozen {
		t.Fatalf("expected status frozen, got %s", frozenPA.Status)
	}
	if frozenPA.FreezeExpiresAt == nil || !frozenPA.FreezeExpiresAt.Equal(now.Add(60*time.Minute)) {
		t.Fatalf("unexpected freeze_expires_at: %v", frozenPA.FreezeExpiresAt)
	}

	var refreshedPayer model.User
	db.First(&refreshedPayer, payer.ID)
	if !refreshedPayer.AvailableBalance.Equal(decimal.RequireFromString("50.00")) {
		t.Fatalf("expected available_balance 50.00, got %s", refreshedPayer.AvailableBalance)
	}
	if !refreshedPayer.FrozenBalance.Equal(decimal.RequireFromString("100.00")) {
		t.Fatalf("expected frozen_balance 100.00, got %s", refreshedPayer.FrozenBalance)
	}

	// 2. 冻结期间尝试再扣 60 LDC（可用余额仅 50 LDC）应失败
	if err := FreezeBalance(db, payer.ID, decimal.RequireFromString("60.00")); err == nil || err.Error() != common.InsufficientBalance {
		t.Fatalf("expected insufficient balance error, got %v", err)
	}

	// 3. 商户部分实扣 65.50 LDC（10% 费率），余款 34.50 自动解冻退回
	merchantPayCfg := &model.UserPayConfig{
		FeeRate:   decimal.RequireFromString("0.10"),
		ScoreRate: decimal.RequireFromString("1.00"),
	}
	captureTime := now.Add(10 * time.Minute)
	settleAt := captureTime.Add(7 * 24 * time.Hour)
	capturedPA, order, err := CapturePreAuthInTx(db, pa.ID, pa.ClientID, decimal.RequireFromString("65.50"), merchantPayCfg, settleAt, captureTime)
	if err != nil {
		t.Fatalf("CapturePreAuthInTx failed: %v", err)
	}
	if capturedPA.Status != model.PreAuthStatusCaptured {
		t.Fatalf("expected captured, got %s", capturedPA.Status)
	}
	if !capturedPA.CapturedAmount.Equal(decimal.RequireFromString("65.50")) {
		t.Fatalf("expected captured_amount 65.50, got %s", capturedPA.CapturedAmount)
	}
	if !capturedPA.ReleasedAmount.Equal(decimal.RequireFromString("34.50")) {
		t.Fatalf("expected released_amount 34.50, got %s", capturedPA.ReleasedAmount)
	}
	if order == nil || order.Type != model.OrderTypePreAuth || !order.Amount.Equal(decimal.RequireFromString("65.50")) {
		t.Fatalf("unexpected captured order: %+v", order)
	}

	// 验证付款方余额：50 + 34.50 = 84.50，冻结归 0
	db.First(&refreshedPayer, payer.ID)
	if !refreshedPayer.AvailableBalance.Equal(decimal.RequireFromString("84.50")) {
		t.Fatalf("expected payer available_balance 84.50, got %s", refreshedPayer.AvailableBalance)
	}
	if !refreshedPayer.FrozenBalance.Equal(decimal.Zero) {
		t.Fatalf("expected payer frozen_balance 0, got %s", refreshedPayer.FrozenBalance)
	}
	if !refreshedPayer.TotalPayment.Equal(decimal.RequireFromString("65.50")) {
		t.Fatalf("expected payer total_payment 65.50, got %s", refreshedPayer.TotalPayment)
	}

	// 验证商户延迟入账：65.50 - 6.55 = 58.95
	var refreshedMerchant model.User
	db.First(&refreshedMerchant, merchant.ID)
	if !refreshedMerchant.PendingBalance.Equal(decimal.RequireFromString("58.95")) {
		t.Fatalf("expected merchant pending_balance 58.95, got %s", refreshedMerchant.PendingBalance)
	}

	var transfer model.OrderTransfer
	if err := db.Where("order_id = ?", order.ID).First(&transfer).Error; err != nil {
		t.Fatalf("expected OrderTransfer created, err: %v", err)
	}
	if !transfer.Amount.Equal(decimal.RequireFromString("58.95")) {
		t.Fatalf("expected transfer amount 58.95, got %s", transfer.Amount)
	}

	// 4. 重复核销应被拒绝
	if _, _, err := CapturePreAuthInTx(db, pa.ID, pa.ClientID, decimal.RequireFromString("1.00"), merchantPayCfg, settleAt, captureTime); err == nil {
		t.Fatalf("expected duplicate capture to fail")
	}
}

func TestPreAuthReleaseAndCancel(t *testing.T) {
	db := setupPreAuthTestDB(t)
	payer, merchant := seedTestUsers(t, db, "200.00")
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)

	// 场景 A：待确认状态直接取消
	paPending := seedPendingPreAuth(t, db, 200001, merchant.ID, "50.00", 120, now.Add(15*time.Minute))
	cancelled, err := ReleasePreAuthInTx(db, paPending.ID, paPending.ClientID, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("cancel pending preauth failed: %v", err)
	}
	if cancelled.Status != model.PreAuthStatusCancelled {
		t.Fatalf("expected cancelled, got %s", cancelled.Status)
	}

	// 场景 B：冻结后商户主动解冻
	paFrozen := seedPendingPreAuth(t, db, 200002, merchant.ID, "80.00", 120, now.Add(15*time.Minute))
	if _, err := ConfirmPreAuthInTx(db, paFrozen.ID, payer, nil, now); err != nil {
		t.Fatalf("confirm failed: %v", err)
	}

	released, err := ReleasePreAuthInTx(db, paFrozen.ID, paFrozen.ClientID, now.Add(5*time.Minute))
	if err != nil {
		t.Fatalf("release frozen preauth failed: %v", err)
	}
	if released.Status != model.PreAuthStatusReleased || !released.ReleasedAmount.Equal(decimal.RequireFromString("80.00")) {
		t.Fatalf("unexpected released state: %+v", released)
	}

	var refreshedPayer model.User
	db.First(&refreshedPayer, payer.ID)
	if !refreshedPayer.AvailableBalance.Equal(decimal.RequireFromString("200.00")) || !refreshedPayer.FrozenBalance.Equal(decimal.Zero) {
		t.Fatalf("expected balance restored to 200.00 / frozen 0, got %s / %s", refreshedPayer.AvailableBalance, refreshedPayer.FrozenBalance)
	}
}

func TestPreAuthAutoExpire(t *testing.T) {
	db := setupPreAuthTestDB(t)
	payer, merchant := seedTestUsers(t, db, "100.00")
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)

	pa := seedPendingPreAuth(t, db, 300001, merchant.ID, "40.00", 30, now.Add(15*time.Minute))
	if _, err := ConfirmPreAuthInTx(db, pa.ID, payer, nil, now); err != nil {
		t.Fatalf("confirm failed: %v", err)
	}

	// 未到期前不能自动过期解冻
	if _, err := ExpireFrozenPreAuthInTx(db, pa.ID, now.Add(29*time.Minute)); err == nil {
		t.Fatalf("expected premature expire to fail")
	}

	// 超过到期时间后禁止商户再核销
	expiredTime := now.Add(31 * time.Minute)
	if _, _, err := CapturePreAuthInTx(db, pa.ID, pa.ClientID, decimal.RequireFromString("10.00"), nil, expiredTime, expiredTime); err == nil || err.Error() != PreAuthFreezeExpired {
		t.Fatalf("expected freeze expired error on capture, got %v", err)
	}

	// 执行到期自动解冻
	expiredPA, err := ExpireFrozenPreAuthInTx(db, pa.ID, expiredTime)
	if err != nil {
		t.Fatalf("ExpireFrozenPreAuthInTx failed: %v", err)
	}
	if expiredPA.Status != model.PreAuthStatusExpired || !expiredPA.ReleasedAmount.Equal(decimal.RequireFromString("40.00")) {
		t.Fatalf("unexpected expired preauth: %+v", expiredPA)
	}

	var refreshedPayer model.User
	db.First(&refreshedPayer, payer.ID)
	if !refreshedPayer.AvailableBalance.Equal(decimal.RequireFromString("100.00")) || !refreshedPayer.FrozenBalance.Equal(decimal.Zero) {
		t.Fatalf("expected balance restored to 100.00 / frozen 0, got %s / %s", refreshedPayer.AvailableBalance, refreshedPayer.FrozenBalance)
	}
}

func TestPreAuthDailyLimitIncludesFrozen(t *testing.T) {
	db := setupPreAuthTestDB(t)
	payer, merchant := seedTestUsers(t, db, "500.00")
	now := time.Now()
	limit := int64(150)
	payerCfg := &model.UserPayConfig{DailyLimit: &limit}

	pa1 := seedPendingPreAuth(t, db, 400001, merchant.ID, "100.00", 60, now.Add(15*time.Minute))
	if _, err := ConfirmPreAuthInTx(db, pa1.ID, payer, payerCfg, now); err != nil {
		t.Fatalf("first freeze should succeed: %v", err)
	}

	// 当日已冻结 100 LDC，再冻结 60 LDC 超过 150 每日限额应拦截
	pa2 := seedPendingPreAuth(t, db, 400002, merchant.ID, "60.00", 60, now.Add(15*time.Minute))
	if _, err := ConfirmPreAuthInTx(db, pa2.ID, payer, payerCfg, now); err == nil || err.Error() != common.DailyLimitExceeded {
		t.Fatalf("expected daily limit exceeded error, got %v", err)
	}
}
