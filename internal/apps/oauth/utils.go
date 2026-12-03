/*
 * MIT License
 *
 * Copyright (c) 2025 linux.do
 *
 * Permission is hereby granted, free of charge, to any person obtaining a copy
 * of this software and associated documentation files (the "Software"), to deal
 * in the Software without restriction, including without limitation the rights
 * to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
 * copies of the Software, and to permit persons to whom the Software is
 * furnished to do so, subject to the following conditions:
 *
 * The above copyright notice and this permission notice shall be included in all
 * copies or substantial portions of the Software.
 *
 * THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
 * IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
 * FITNESS FOR A PARTICULAR PURPOSE AND NON-INFRINGEMENT. IN NO EVENT SHALL THE
 * AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
 * LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
 * OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
 * SOFTWARE.
 */

package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/go-jose/go-jose/v4"
	"github.com/google/uuid"
	"github.com/linux-do/credit/internal/common"
	"github.com/linux-do/credit/internal/config"
	"github.com/linux-do/credit/internal/db"
	"github.com/linux-do/credit/internal/model"
	"github.com/linux-do/credit/internal/util"
	"gorm.io/gorm"
)

// GetUserIDFromSession 从网页登录会话读取用户 ID，缺失时返回 0。
func GetUserIDFromSession(s sessions.Session) int64 {
	userID, ok := s.Get(UserIDKey).(int64)
	if !ok {
		return 0
	}
	return userID
}

// GetUserIDFromContext 从当前请求的 Session 读取用户 ID，缺失时返回 0。
func GetUserIDFromContext(c *gin.Context) int64 {
	session := sessions.Default(c)
	return GetUserIDFromSession(session)
}

// authorizeUser 检查已加载用户的白名单和风控状态，并记录访问审计。
func authorizeUser(ctx context.Context, c *gin.Context, user model.User) {
	if !config.Config.App.IsUserAllowed(user.Username) {
		c.AbortWithStatusJSON(http.StatusForbidden, util.Err(common.UserNotWhitelisted))
		return
	}

	// log
	LogForAudit(ctx, &user, c)

	// set user info
	util.SetToContext(c, UserObjKey, &user)

	// 负数 ID 的公共账号不参与 OpenAPI 风险检查
	if user.ID > 0 {
		if risk, ok := checkOpenAPIUserRisk(ctx, user.ID); ok {
			if blocked := applyOpenAPIUserRisk(c, risk); blocked {
				return
			}
		}
	}

	// next
	c.Next()
}

// saveLoginUser 供网页登录和微应用首次开户共用。
func saveLoginUser(ctx context.Context, userInfo model.OAuthUserInfo) (*model.User, error) {
	var user model.User
	err := db.DB(ctx).Transaction(func(tx *gorm.DB) error {
		var holder model.User
		if conflictErr := tx.Where("username = ? AND id != ?", userInfo.Username, userInfo.GetID()).First(&holder).Error; conflictErr == nil {
			// 负数 ID 均为公共账号，用户名由系统控制，不允许被释放
			if holder.ID < 0 {
				return fmt.Errorf("用户名 %s 已被公共账号占用", holder.Username)
			}
			// 用户名来自 OAuth 且可能被改名复用；冲突时只释放旧用户名，不禁用原账号。
			newUsername := fmt.Sprintf("__released_username__:%d:%s", holder.ID, uuid.NewString())
			if updateErr := tx.Model(&holder).Update("username", newUsername).Error; updateErr != nil {
				return updateErr
			}
		} else if !errors.Is(conflictErr, gorm.ErrRecordNotFound) {
			return conflictErr
		}

		// 根据 ID 处理当前用户的 更新 或 创建
		if queryErr := tx.Where("id = ?", userInfo.GetID()).First(&user).Error; queryErr == nil {
			// 用户已存在 -> 更新信息
			if activeErr := user.CheckActive(); activeErr != nil {
				return activeErr
			}
			user.UpdateFromOAuthInfo(&userInfo)
			if saveErr := tx.Save(&user).Error; saveErr != nil {
				return saveErr
			}
		} else if errors.Is(queryErr, gorm.ErrRecordNotFound) {
			// 用户不存在 -> 创建新用户
			user = model.User{}
			if createErr := user.CreateWithInitialCredit(tx, &userInfo); createErr != nil {
				return createErr
			}
		} else {
			return queryErr
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return &user, nil
}

// mappKeyCache 保存当前实例从论坛拉取的 JWT 验签公钥。
type mappKeyCache struct {
	mu        sync.Mutex
	keys      jose.JSONWebKeySet
	fetched   time.Time // 最近一次拉取成功的时间，用来计算缓存有效期。
	attempted time.Time // 最近一次发起拉取的时间，用来限制刷新频率。
}

// get 根据 JWT 头里的 kid 查找公钥，必要时同步向论坛重新拉取。
func (cache *mappKeyCache) get(ctx context.Context, endpoint, kid string) (jose.JSONWebKey, error) {
	// 同一实例只允许一个请求刷新公钥。返回公钥后，调用方可以并发验签。
	cache.mu.Lock()
	defer cache.mu.Unlock()

	keys := cache.keys.Key(kid)
	// 缓存过期或遇到未知 kid 时可刷新公钥，两次尝试需要间隔一段时间。
	if (len(keys) == 0 || time.Since(cache.fetched) >= mappJWKSCacheTTL) && time.Since(cache.attempted) >= mappJWKSRefreshInterval {
		cache.attempted = time.Now()
		resp, err := util.Request(ctx, http.MethodGet, endpoint, nil, nil, nil)
		if err != nil {
			return jose.JSONWebKey{}, err
		}
		defer resp.Body.Close()
		var refreshed jose.JSONWebKeySet
		if resp.StatusCode != http.StatusOK || resp.Request.URL.String() != endpoint ||
			json.NewDecoder(resp.Body).Decode(&refreshed) != nil || len(refreshed.Keys) == 0 {
			return jose.JSONWebKey{}, errors.New(mappJWTInvalid)
		}
		cache.keys, cache.fetched = refreshed, time.Now()
		keys = refreshed.Key(kid)
	}
	// 从有效缓存中取出与 kid 唯一匹配的 ES256 验签公钥。
	if len(keys) != 1 || time.Since(cache.fetched) >= mappJWKSCacheTTL ||
		!keys[0].IsPublic() || keys[0].Use != "sig" || keys[0].Algorithm != string(jose.ES256) {
		return jose.JSONWebKey{}, errors.New(mappJWTInvalid)
	}
	return keys[0], nil
}
