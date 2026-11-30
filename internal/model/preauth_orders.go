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

package model

import (
	"context"
	"fmt"
	"time"

	"github.com/linux-do/credit/internal/db"
	"github.com/linux-do/credit/internal/db/idgen"
	"github.com/linux-do/credit/internal/util"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type PreAuthStatus string

const (
	PreAuthStatusPending   PreAuthStatus = "pending"   // 待用户确认冻结
	PreAuthStatusFrozen    PreAuthStatus = "frozen"    // 已冻结，余额锁定中
	PreAuthStatusCaptured  PreAuthStatus = "captured"  // 已核销扣款（含部分核销）
	PreAuthStatusReleased  PreAuthStatus = "released"  // 商户已主动解冻
	PreAuthStatusExpired   PreAuthStatus = "expired"   // 已过期（未确认超时或冻结到期自动解冻）
	PreAuthStatusCancelled PreAuthStatus = "cancelled" // 商户在用户确认前取消
)

const (
	DefaultPreAuthFreezeMinutes        = 1440  // 默认冻结 24 小时
	DefaultPreAuthMaxFreezeMinutes     = 43200 // 最长冻结 30 天
	DefaultPreAuthConfirmExpireMinutes = 15    // 默认 15 分钟内需用户确认
)

// PreAuthOrder 预授权冻结单
type PreAuthOrder struct {
	ID               uint64          `json:"id,string" gorm:"primaryKey"`
	PreAuthNo        string          `json:"preauth_no" gorm:"-"`
	ConfirmToken     string          `json:"confirm_token,omitempty" gorm:"size:64;uniqueIndex"`
	OrderName        string          `json:"order_name" gorm:"size:64;not null;index"`
	MerchantOrderNo  *string         `json:"merchant_order_no" gorm:"size:64;index:idx_preauth_merchant_order_no;uniqueIndex:idx_preauth_client_merchant_order,priority:2"`
	ClientID         string          `json:"client_id" gorm:"size:64;not null;index:idx_preauth_client_status,priority:1;uniqueIndex:idx_preauth_client_merchant_order,priority:1"`
	PayerUserID      int64           `json:"payer_user_id,string" gorm:"index:idx_preauth_payer_status_created,priority:1"`
	PayeeUserID      int64           `json:"payee_user_id,string" gorm:"index:idx_preauth_payee_status_created,priority:1"`
	PayerUsername    string          `json:"payer_username" gorm:"-:migration;->"`
	PayeeUsername    string          `json:"payee_username" gorm:"-:migration;->"`
	FrozenAmount     decimal.Decimal `json:"frozen_amount" gorm:"type:numeric(20,2);not null"`
	CapturedAmount   decimal.Decimal `json:"captured_amount" gorm:"type:numeric(20,2);default:0;not null"`
	ReleasedAmount   decimal.Decimal `json:"released_amount" gorm:"type:numeric(20,2);default:0;not null"`
	FreezeMinutes    int             `json:"freeze_minutes" gorm:"not null"`
	Status           PreAuthStatus   `json:"status" gorm:"type:varchar(20);not null;index:idx_preauth_client_status,priority:2;index:idx_preauth_payer_status_created,priority:2;index:idx_preauth_payee_status_created,priority:2;index:idx_preauth_status_confirm_exp,priority:1;index:idx_preauth_status_freeze_exp,priority:1"`
	OrderID          *uint64         `json:"order_id,string,omitempty" gorm:"index"`
	Remark           string          `json:"remark" gorm:"size:255"`
	NotifyURL        string          `json:"notify_url" gorm:"size:255"`
	RedirectURI      string          `json:"redirect_uri" gorm:"size:255"`
	IsTestMode       bool            `json:"is_test_mode" gorm:"default:false;not null"`
	ConfirmExpiresAt time.Time       `json:"confirm_expires_at" gorm:"not null;index:idx_preauth_status_confirm_exp,priority:2"`
	FrozenAt         *time.Time      `json:"frozen_at,omitempty"`
	FreezeExpiresAt  *time.Time      `json:"freeze_expires_at,omitempty" gorm:"index:idx_preauth_status_freeze_exp,priority:2"`
	CapturedAt       *time.Time      `json:"captured_at,omitempty"`
	ReleasedAt       *time.Time      `json:"released_at,omitempty"`
	CreatedAt        time.Time       `json:"created_at" gorm:"autoCreateTime;index:idx_preauth_payer_status_created,priority:3;index:idx_preauth_payee_status_created,priority:3"`
	UpdatedAt        time.Time       `json:"updated_at" gorm:"autoUpdateTime;index"`
}

func (p *PreAuthOrder) BeforeCreate(*gorm.DB) error {
	if p.ID == 0 {
		p.ID = idgen.NextUint64ID()
	}
	if p.ConfirmToken == "" {
		p.ConfirmToken = util.GenerateUniqueIDSimple()
	}
	return nil
}

func (p *PreAuthOrder) AfterFind(*gorm.DB) error {
	p.PreAuthNo = fmt.Sprintf("%018d", p.ID)
	return nil
}

// GetPreAuthDefaultFreezeMinutes 获取默认冻结时长（分钟）
func GetPreAuthDefaultFreezeMinutes(ctx context.Context) int {
	val, err := GetIntByKey(ctx, ConfigKeyPreAuthDefaultFreezeMinutes)
	if err != nil || val <= 0 {
		return DefaultPreAuthFreezeMinutes
	}
	return val
}

// GetPreAuthMaxFreezeMinutes 获取最大冻结时长（分钟）
func GetPreAuthMaxFreezeMinutes(ctx context.Context) int {
	val, err := GetIntByKey(ctx, ConfigKeyPreAuthMaxFreezeMinutes)
	if err != nil || val <= 0 {
		return DefaultPreAuthMaxFreezeMinutes
	}
	return val
}

// GetPreAuthConfirmExpireMinutes 获取待确认预授权单过期时长（分钟）
func GetPreAuthConfirmExpireMinutes(ctx context.Context) int {
	val, err := GetIntByKey(ctx, ConfigKeyPreAuthConfirmExpireMinutes)
	if err != nil || val <= 0 {
		return DefaultPreAuthConfirmExpireMinutes
	}
	return val
}

// ExpirePendingPreAuthOrders 将已超时的 pending 预授权单置为 expired
func ExpirePendingPreAuthOrders(ctx context.Context, now time.Time) (int64, error) {
	result := db.DB(ctx).Model(&PreAuthOrder{}).
		Where("status = ? AND confirm_expires_at <= ?", PreAuthStatusPending, now).
		Update("status", PreAuthStatusExpired)
	return result.RowsAffected, result.Error
}

// GetExpiredFrozenPreAuthOrders 查询已到期的冻结中预授权单
func GetExpiredFrozenPreAuthOrders(ctx context.Context, now time.Time, limit int) ([]PreAuthOrder, error) {
	var orders []PreAuthOrder
	err := db.DB(ctx).
		Where("status = ? AND freeze_expires_at IS NOT NULL AND freeze_expires_at <= ?", PreAuthStatusFrozen, now).
		Order("freeze_expires_at ASC").
		Limit(limit).
		Find(&orders).Error
	return orders, err
}
