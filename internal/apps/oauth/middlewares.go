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

package oauth

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/linux-do/credit/internal/common"
	"github.com/linux-do/credit/internal/config"
	"github.com/linux-do/credit/internal/db"
	"github.com/linux-do/credit/internal/model"
	"github.com/linux-do/credit/internal/otel_trace"
	"github.com/linux-do/credit/internal/util"
	"gorm.io/gorm"
)

type loginRequiredAuditLog struct {
	UserID     int64  `json:"user_id"`
	Username   string `json:"username"`
	ClientIP   string `json:"client_ip"`
	Method     string `json:"method"`
	Path       string `json:"path"`
	RequestURI string `json:"request_uri"`
	UserAgent  string `json:"user_agent"`
	Referer    string `json:"referer"`
}

func LoginRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		// init trace
		ctx, span := otel_trace.Start(c.Request.Context(), "LoginRequired")
		defer span.End()

		// load user
		userId := GetUserIDFromContext(c)
		if userId == 0 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error_msg": common.UnAuthorized, "data": nil})
			return
		}

		// load user from db to make sure is active
		var user model.User
		tx := db.DB(ctx).Where("id = ? AND is_active = ?", userId, true).First(&user)
		if tx.Error != nil {
			if errors.Is(tx.Error, gorm.ErrRecordNotFound) {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error_msg": common.UnAuthorized, "data": nil})
				return
			}
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error_msg": tx.Error.Error(), "data": nil})
			return
		}

		authorizeUser(ctx, c, user)
	}
}

// VerifyMapp 校验平台 JWT，并将已验签的社区用户 ID 放入上下文。
func VerifyMapp() gin.HandlerFunc {
	var keys mappKeyCache
	return func(c *gin.Context) {
		userID, ok := verifyMappRequest(c.Request, &keys)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, util.Err(common.UnAuthorized))
			return
		}
		util.SetToContext(c, mappUserIDKey, userID)
		c.Next()
	}
}

// MappUserRequired 信任验签中间件提供的 ID
func MappUserRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		userID := c.MustGet(mappUserIDKey).(int64)
		user := new(model.User)
		err := user.GetByID(db.DB(ctx), userID)
		status, message := http.StatusInternalServerError, mappUserLoadFailed
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if !config.Config.Mapp.AutoRegister {
				c.AbortWithStatusJSON(http.StatusForbidden, util.Err(mappWebSignupRequired))
				return
			}

			var profile model.OAuthUserInfo
			profile, err = mappLoginProfile(ctx, userID, c.Query("username"))
			if err == nil {
				user, err = saveLoginUser(ctx, profile)
			} else {
				status, message = http.StatusBadGateway, err.Error()
				switch message {
				case mappUsernameRequired:
					status = http.StatusBadRequest
				case mappProfileMismatch:
					status = http.StatusForbidden
				}
			}
		} else if err == nil {
			if err = user.CheckActive(); err != nil {
				status, message = http.StatusForbidden, err.Error()
			}
		}

		if err != nil {
			c.AbortWithStatusJSON(status, util.Err(message))
			return
		}
		authorizeUser(ctx, c, *user)
	}
}
