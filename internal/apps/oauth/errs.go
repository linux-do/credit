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

const (
	InvalidState        = "非法登录请求"
	IDTokenVerifyFailed = "ID Token 验证失败"
	NonceMismatch       = "nonce 不匹配，可能存在重放攻击"
	InvalidOAuthUserID  = "OAuth 用户 ID 非法"
)

const (
	mappJWTInvalid         = "微应用 JWT 无效"
	mappUsernameRequired   = "首次登录需要社区用户名"
	mappProfileUnavailable = "无法获取社区用户资料"
	mappProfileMismatch    = "社区资料与登录账号不匹配"
	mappTrustLevelInvalid  = "无法获取社区信任等级"
	mappUserLoadFailed     = "读取或创建账号失败"
	mappWebSignupRequired  = "请先前往 Credit 网页版开户"
)
