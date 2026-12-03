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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/linux-do/credit/internal/common"
	"github.com/linux-do/credit/internal/config"
	"github.com/linux-do/credit/internal/model"
	"github.com/linux-do/credit/internal/otel_trace"
	"go.opentelemetry.io/otel/codes"
)

// doOAuth 执行 OAuth2/OIDC 认证流程
func doOAuth(ctx context.Context, code string, nonce string) (*model.User, error) {
	ctx, span := otel_trace.Start(ctx, "OAuth")
	defer span.End()

	// 使用授权码换取 Token
	token, err := oauthConf.Exchange(ctx, code)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}

	var userInfo model.OAuthUserInfo

	if oidcVerifier != nil {
		if rawIDToken, ok := token.Extra("id_token").(string); ok {
			idToken, verifyErr := oidcVerifier.Verify(ctx, rawIDToken)
			if verifyErr != nil {
				err := fmt.Errorf("%s: %w", IDTokenVerifyFailed, verifyErr)
				span.SetStatus(codes.Error, err.Error())
				return nil, err
			}
			if nonce != "" && idToken.Nonce != nonce {
				span.SetStatus(codes.Error, NonceMismatch)
				return nil, errors.New(NonceMismatch)
			}
			if claimsErr := idToken.Claims(&userInfo); claimsErr != nil {
				span.SetStatus(codes.Error, claimsErr.Error())
				return nil, claimsErr
			}
		}
	}

	if userInfo.GetID() == 0 {
		client := oauthConf.Client(ctx, token)
		resp, httpErr := client.Get(config.Config.OAuth2.UserEndpoint)
		if httpErr != nil {
			span.SetStatus(codes.Error, httpErr.Error())
			return nil, httpErr
		}
		defer resp.Body.Close()

		responseData, readErr := io.ReadAll(resp.Body)
		if readErr != nil {
			span.SetStatus(codes.Error, readErr.Error())
			return nil, readErr
		}
		if unmarshalErr := json.Unmarshal(responseData, &userInfo); unmarshalErr != nil {
			span.SetStatus(codes.Error, unmarshalErr.Error())
			return nil, unmarshalErr
		}
	}

	// 负数 ID 为系统保留区间（公共账号），外部 OAuth 流程不允许产生
	if userInfo.GetID() < 0 {
		err = errors.New(InvalidOAuthUserID)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}

	if !userInfo.Active {
		err = errors.New(common.BannedAccount)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}

	user, err := saveLoginUser(ctx, userInfo)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}

	return user, nil
}

type mappClaims struct {
	jwt.Claims
	AppID     string   `json:"app_id"`
	Scopes    []string `json:"scopes"`
	Method    string   `json:"htm"`
	URL       string   `json:"htu"`
	QueryKeys []string `json:"query_keys"`
}

// verifyMappRequest 用配置的社区公钥验签，再核对令牌是否适用于当前请求。
func verifyMappRequest(r *http.Request, keys *mappKeyCache) (int64, bool) {
	cfg := config.Config.Mapp
	raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(raw) > mappJWTMaxSize || cfg.AppID == "" {
		return 0, false
	}
	token, err := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil {
		return 0, false
	}
	header := token.Headers[0]
	if header.KeyID == "" || header.ExtraHeaders[jose.HeaderKey("typ")] != mappJWTType {
		return 0, false
	}
	// kid 用于在配置社区的公钥中选择验签密钥。
	key, err := keys.get(r.Context(), cfg.Issuer+mappJWKSPath, header.KeyID)
	var claims mappClaims
	if err != nil || token.Claims(key, &claims) != nil {
		return 0, false
	}

	now := time.Now()
	expected := jwt.Expected{Issuer: cfg.Issuer, AnyAudience: jwt.Audience{cfg.PublicOrigin}, Time: now}
	expiresAt := claims.Expiry.Time()
	lifetime := expiresAt.Sub(claims.IssuedAt.Time())
	if claims.IssuedAt == nil || claims.NotBefore == nil || !expiresAt.After(now) ||
		lifetime <= 0 || lifetime > mappJWTMaxLifetime || claims.ValidateWithLeeway(expected, mappJWTLeeway) != nil {
		return 0, false
	}

	// 令牌绑定应用和 HTTP 方法。
	if claims.AppID != cfg.AppID ||
		!slices.Equal(claims.Scopes, []string{mappRequestScope}) ||
		claims.Method != r.Method {
		return 0, false
	}

	// 路径和固定查询参数与签名一致，只有 query_keys 允许的参数可以追加。
	boundPath, fixedQuery, _ := strings.Cut(claims.URL, "?")
	requestPath, rawQuery, _ := strings.Cut(cfg.PublicOrigin+r.RequestURI, "?")
	extraQuery, ok := strings.CutPrefix(rawQuery, fixedQuery)
	fixed, err := url.ParseQuery(fixedQuery)
	if boundPath != requestPath || !ok || err != nil || fixed.Has(mappReservedQueryKey) {
		return 0, false
	}
	if extraQuery != "" {
		if fixedQuery != "" {
			extraQuery, ok = strings.CutPrefix(extraQuery, "&")
		}
		dynamic, err := url.ParseQuery(extraQuery)
		if !ok || err != nil || len(dynamic) == 0 {
			return 0, false
		}
		for name, values := range dynamic {
			if name == mappReservedQueryKey || len(values) != 1 || fixed.Has(name) || !slices.Contains(claims.QueryKeys, name) {
				return 0, false
			}
		}
	}

	// 使用已验签的 sub 作为论坛用户 ID。
	id, err := strconv.ParseUint(claims.Subject, 10, 63)
	if err != nil || strings.HasPrefix(claims.Subject, "0") {
		return 0, false
	}
	return int64(id), true
}

// mappLoginProfile 用 SDK 提供的用户名查找论坛资料，开户身份以已验签的 ID 为准。
func mappLoginProfile(ctx context.Context, userID int64, username string) (model.OAuthUserInfo, error) {
	if username == "" {
		return model.OAuthUserInfo{}, errors.New(mappUsernameRequired)
	}
	profile, err := (&model.User{Username: username}).GetForumProfile(ctx, config.Config.Mapp.Issuer)
	if err != nil {
		return model.OAuthUserInfo{}, errors.New(mappProfileUnavailable)
	}
	if profile.ID != userID || profile.Username == "" {
		return model.OAuthUserInfo{}, errors.New(mappProfileMismatch)
	}
	if profile.TrustLevel > model.TrustLevelLeader {
		return model.OAuthUserInfo{}, errors.New(mappTrustLevelInvalid)
	}
	return model.OAuthUserInfo{
		Id:         profile.ID,
		Username:   profile.Username,
		Name:       profile.Name,
		Active:     true,
		AvatarUrl:  profile.AvatarUrl,
		TrustLevel: profile.TrustLevel,
	}, nil
}
