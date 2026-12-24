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

const (
	PreAuthNotFound        = "预授权单不存在"
	PreAuthRequestConflict = "商户订单号已存在且参数不一致"
	PreAuthFreezeTooLong   = "冻结时长超过系统允许的最大值"
	PreAuthFreezeInvalid   = "冻结时长必须大于0分钟"
	PreAuthNoInvalid       = "预授权单号格式错误"
	PreAuthTargetRequired  = "请提供 preauth_no 或 out_trade_no"
	MerchantInfoNotFound   = "商户信息不存在"
	PayConfigNotFound      = "支付配置不存在"
)
