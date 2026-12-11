# 045：ACME 页面的 CA 选择，与 ZeroSSL 的 external account binding

[English](045-acme-ca-presets.md) | [简体中文](045-acme-ca-presets.zh-CN.md)

状态：已接受（2026-12-11）。基于[决定 007](007-acme-client.zh-CN.md)，fit 自己的 ACME 客户端，
建于 `golang.org/x/crypto/acme`。

## 背景

fit 用 ACME 从 `acme.directory` 指定的 CA 获取证书，不设置时为 Let's Encrypt；该字段可填任意 directory URL，
而工作台的 ACME 页面把它与其他字段一样渲染成文本框。用户要求（2026-12-11）让页面以选择的方式提供 CA——
Let's Encrypt 或 ZeroSSL——选中后填入该 CA 的默认值，同时仍允许用户用自己的 CA。

ZeroSSL 的 ACME 服务会拒绝没有 external account binding 的账户注册（RFC 8555 第 7.3.4 节）：其控制台的
Developer 区给出 key identifier 与 HMAC key，注册必须带上它们并用该密钥签名。fit 没有这个设置，所以即使选中
ZeroSSL，也会在申请第一张证书时失败。

## 决定

1. **三个具名目录，作为 config 的常量。** `ACMEDirectoryLetsEncrypt`、`ACMEDirectoryLetsEncryptStaging` 与
   `ACMEDirectoryZeroSSL`；`DefaultACMEDirectory` 是 Let's Encrypt 的。工作台在页面里镜像这些值（有 Go 测试
   比较两者），参考文档列出它们。其他 CA 仍然只是填 `acme.directory` 的 directory URL。

2. **`acme.external_account_binding`：两者一起给出或都不给。** `kid` 与 `hmac_key`，即 CA 的 key identifier 与
   HMAC key，按 CA 的写法用 base64url；注册账户时解码该 key（有无填充均可，标准 base64 也接受），不是合法 base64 的
   值在 `config.Validate` 中报在 `acme.external_account_binding.hmac_key`。它是密钥：助手的脱敏按名称隐藏它，工作台的
   表单把密钥字段遮罩显示。Let's Encrypt 不需要它，且 fit 只对配置了它的 CA 发送它。

3. **注册带上它。** `tlsmgr` 把 `acme.ExternalAccountBinding{KID, Key}` 放进 `x/crypto/acme` 签名的账户注册请求；
   已注册的账户不会重复注册，其密钥与该绑定只在首次注册时使用。要求它的 CA 会拒绝没有它的注册（Pebble 的错误是
   `externalAccountRequired`），日志与助手的回答会说明这一点。

4. **页面选择 CA。** ACME 页面以证书颁发机构开始：Let's Encrypt（默认，不写其 directory）、ZeroSSL，或在仍可编辑的
   `acme.directory` 中手输的其他 directory（包括 Let's Encrypt 的 staging CA）。选 ZeroSSL 会设置 `external_account_binding` 并指向生成
   其值的 Developer 区；页面其余部分是该成员的字段，页面的“问 AI”交给 `tls-acme` 技能，它知道这些预设与该绑定。

## 后果

在页面上即可使用 ZeroSSL，也可以在写下 URL 与密钥后使用任何其他需要 EAB 的 CA。fit 不自己获取 EAB 的值
（ZeroSSL 的 API 可以生成，但那需要该账户的 API key 和另一个网络客户端），也不对注册被拒做特殊重试：它失败、记日志，
下一次尝试与任何失败一样等待。
