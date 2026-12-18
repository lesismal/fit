# 049：fit 的 chunk、range 与 HTTP/2 限制

[English](049-fit-resilience-limits.md) | [简体中文](049-fit-resilience-limits.zh-CN.md)

状态：已接受（2026-12-18）。

## 背景

修正后的健壮性运行给 fit 留下三个失败：`tiny-chunk-flood`（50 万个一字节 chunk 的 chunked
正文，解码后的正文大小仍在 body 上限以内）、`range-bomb`（对 300 KiB vendor 资源请求 1000 个
byte range）和 `madeyoureset`（WINDOW_UPDATE 增量为 0，让服务端每个流都去重置）。用户要求把
fib 更新到最新版，为 fit 增加配置开关，并让这些攻击通过或降级。

## 决定

1. **把 fib 移到最新提交，其中包含新的 chunk 上限。** fib `a022e35` 增加
   `http.Config.MaxChunks`：整体缓存的 chunked 正文超限回答 413，流式正文解码器返回
   `ErrBodyTooLarge`。不设置时 `MaxChunks` 为 0，现有调用方保持原行为。fit 现在使用
   `github.com/lesismal/fib@a022e356...`；fib 请求记录为
   [docs/fib-api-requests.md](../fib-api-requests.md) 的 A111。

2. **给 fit 增加对应开关。** `limits.max_chunks` 传给 fib 的 `MaxChunks`；静态处理器增加
   `max_ranges`，请求的范围数过多时回答 416。bench 配置对健壮性 vendor 路由使用
   `max_chunks 1024` 和 `max_ranges 8`。HTTP/2 字段 `max_http2_streams`、
   `http2_stream_reset_burst` 和 `http2_stream_reset_rate` 传给 fib 的
   `MaxConcurrentStreams`、`StreamResetBurst`、`StreamResetRate`；bench 设置 reset burst 100、
   rate 10，流数量保持 fib 的 250。

3. **不保留流数量上限。** 测试过 32 流的限制，但它对 `madeyoureset` 没有超出 reset 预算的额外
   帮助，也没有改善正常 H2 吞吐；最终 bench 配置保持 250。仅 reset 预算就让重置攻击通过。

4. **字段贯通到产品。** 配置解析、监听器 binding 与重载身份、HTTP 配置、schema JSON、配置参考、
   模板、中文 schema 描述和助手提示词都描述新边界。配置页面由 schema 生成，因此无需专门表单
   就会显示这些字段。

5. **继续测量正常一轮。** 修改后的 fit 单独正常一轮在
   `bench/results/run-20261218-tuned/fit-final-results.json`。HTTP/1.1、h3 与代理场景与上一轮
   相差约 3% 以内；更新 fib 后 fixed/static HTTP/2 场景约低 4–6%。

## 结果

fit 单独重跑全部 42 个攻击的结果在 `bench/results/resilience-final/fit-all.json`：**36/36
个计分攻击全部通过**，包括 `tiny-chunk-flood`、`range-bomb`、`madeyoureset` 和 `abort-storm`。
最终 250 流配置下的 h2c 攻击在 `fit-h2c-final.json` 中重跑；八个全部通过。所有服务器的总表和补充
说明在 `bench/results/resilience-final/report.md`。

## 测试

fib 在推送前通过 `go test -race ./...`。fit 的改动包通过，包括 config/listener/static/schema
测试；提示词变长后调高测试窗口的 assistant 测试，以及 workbench 的中文 schema 测试也通过。
仓库完整 race 运行仍有一个已知失败 `cluster.TestAlertsEndToEnd`，它在干净的改动前树上同样失败，
与新字段无关。

## 影响

fit 剩下的健壮性失败已经修复，同时不改变吞吐场景的请求。产品层面新限制默认不启用，bench 打开它们。
把 fib 更新到最新提交解释了正常一轮中 fixed/static HTTP/2 的小幅变化。
