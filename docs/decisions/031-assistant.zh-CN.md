# 031：工作台中的助手

[English](031-assistant.md) | [简体中文](031-assistant.zh-CN.md)

状态：已采纳（2026-11-06）。2026-11-04 作为开发计划中的 [AI 助手一章](../dev-plan.zh-CN.md) 提出并评审；本文记录其中的选择，
以及 I124 如何实现了第一部分：设置、密钥与模型客户端。基于 [决定 027](027-console-and-store.zh-CN.md)（控制台与 store）
和 [决定 028](028-llm-and-tunnel.zh-CN.md)（llm.proxy）。

*已由[决定 039](039-assistant-switch.zh-CN.md)更新：即使没有 `admin.assistant`，也提供 `ai` 模块（关闭状态），
以便在工作台的设置页中配置并开启。*

## 背景

workbench 编辑的配置中，各种概念（监听、路由、上游、角色）需要时间学习，各种问题（502、配置漂移、即将过期的证书）
要把几个页面一起读才能找到。页面旁的对话可以读取 fit 的运行情况、解释它并起草所要的修改，省去这些阅读。它不能成为绕过
配置所有者的途径，不能让密钥和密码离开本机，也不能给 fib 的 worker 带来新的负担。

## 决定

- **是模型 API 的客户端，而不是模型。** fit 调用用户设置的 API：带密钥的托管 API、本地服务器（Ollama、vLLM、llama.cpp），
  或本 fit 自己的 `llm.proxy`，让网格中的模型为助手服务。共八种：`anthropic`（Messages）、`openai`（Chat Completions）、
  `openai_responses`（Responses）、`gemini`（generateContent）、`azure_openai`（某个部署的 Chat Completions，带
  `api_version`）、`ollama`（`/api/chat`）、`openai_compatible`（任意 `base_url` 上的 Chat Completions）以及 `llm_proxy`。
- **模型起草，人来提交。** 没有任何工具会写配置、版本或 store；页面上的编辑是未保存的草稿，提案要等点击 Apply 并在对话框中
  再次确认。没有无人值守模式（由 I125、I126、I154 实现）。
- **默认关闭。** 没有 `admin.assistant` 时，控制台不提供 `ai` 模块，workbench 不显示助手，也不向任何地方发送任何内容。
  `admin.assistant` 需要 `admin.console`，并与整个 `admin` 一样在 fit 启动时生效。
- **设置先在配置中，然后在 store 中。** `admin.assistant` 包含除密钥外的全部设置：提供方、默认模型、参数、上限、可发送的数据、
  各用户的级别。有 `admin.store` 时，设置页把设置整体保存到 store，此后使用 store 中的设置，正如 store 存在后使用其中的配置：
  文件中的只是最初的设置。若 store 中的设置无法加载（如升级之后），则保留它们不动，使用文件中的设置，并在日志中说明。
  没有 store 时，设置页可以读取和测试，但不能保存，因为密钥无处可存。
- **密钥保存在 store 中，只写不读。** 在设置页输入的密钥进入 store，与 store 的其余内容一起加密，不会再返回：页面只能看到
  提供方是否有密钥、来自哪里（store 或 `api_key_env`），以及 16 位及以上密钥的末四位。密钥从不出现在响应、日志行或错误中：
  即使 API 把它回显，错误中的密钥也会被替换为 `***`，客户端的 `Secret` 类型打印时也是掩码。`api_key_env` 指定在调用时读取的
  环境变量，供没有 store 的 fit 使用。密钥只经 https 发送，或发往回环主机；提供方的 `headers` 不能设置密钥所用的请求头。
- **store 的分区，fitstore 版本 3。** store 在配置与控制台用户旁保存命名的分区；助手的分区为 `assistant`：`{"settings", "keys"}`。
  有分区的 store 写为版本 3；没有分区的仍为版本 2，使不支持分区的旧版 fit 仍能打开；版本 1 和 2 照常读取。分区不会导出：
  `fit store export` 与 Admin API 的导出只包含配置与用户，不包含密钥。
- **一个模型客户端，基于 fib 的异步 HTTP 客户端**（`assistant/model`）。调用只发起、从不等待：按类型由系统提示、消息与工具
  构造请求；回答（SSE 或 Ollama 的 NDJSON）边到达边解析为文本、思考与工具调用，以及 API 统计的 token。每次调用都有上限：
  连接、首字节、片段之间的停顿以及整个调用由提供方的超时限制（10s、2m、1m、10m）；一行或一个事件不超过 1 MiB，整个回答不超过
  `limits.max_stream_bytes`（8 MiB），工具调用不超过 64 个，失败回答的消息只读 8 KiB。只有在尚未取得任何回答时才重试
  （`retries`，2 次）：连接失败、在回答前连接被关闭，或返回 408、429、500、502、503、504、529，按 API 要求的 Retry-After
  等待，最多 10s。调用方取消时（如浏览器离开），调用的连接会被关闭，API 也就停止处理它。
- **思考与工具调用按各 API 的要求送回。** Anthropic 的思考块及其签名、Gemini 函数调用上的思考签名，以及各类型自己的工具结果
  形式（`tool` 消息、`tool_result` 块、`function_call_output` 项、`functionResponse`）都保存在消息中，使工具调用能够往返。
  模型写出的不是 JSON 的参数会作为字符串保存并加以标记，供代理循环作为错误交回。
- **`llm_proxy` 提供方**经回环地址调用 `llm.proxy.api`（无论它监听在哪个地址），使用代理的某个 API 密钥。经 TLS 时，客户端
  固定代理自己的证书（从其 `cert_file` 读取），而不是为自签名证书信任某个 CA。
- **工具注册表、技能、级别、对话与审计日志** 按开发计划该章的设定，在 I125–I130 与 I152–I154 中基于本文记录的设置实现：
  `limits` 限制对话、工具调用与结果，`data` 限制可发送的日志，`users` 与 `default_level`（off、read、edit、propose、apply）
  决定各控制台用户可做的事。

- **代理循环（I125）** 在 fit 中运行，而不在浏览器中：一次对话是一个请求 `POST /api/m/ai/chat`，以 SSE 应答；期间 fit
  调用模型、运行它要求的工具、再调用模型，直到得到回答、向用户提问或达到上限。每次调用都重新组装上下文：系统提示（角色、
  概念、规则、回答的语言）、浏览器所在的页面、技能目录（I127），以及模型窗口内的历史：先截断早期的工具结果，再由
  模型把早期轮次总结为摘要，摘要随对话保存。用户的话按原样发送。
- **工具注册表**（`assistant.Registry`）：每个工具有名称、分组、JSON Schema、所需的最低级别、可选的低于
  `max_tool_result_bytes` 的上限，以及运行的位置。读取类工具在控制台的线程池（控制台自己的四个工作线程）上运行，以进程内调用
  Admin API 处理函数的方式读取（与 workbench 页面的调用方式相同），每次最多 30 秒；`ask_user` 以其问题结束本次流，所选随下一个
  请求作为该调用的结果返回。每个结果都会脱敏（密钥、哈希、令牌、私钥、各提供方的密钥、`data.redact`），不读取的成员被略去，
  截断到上限并注明，并作为数据加以标示。
- **fit 自身的日志保留一个环形缓冲**，存放最近 1000 条消息（每条最多 2 KiB），供 `log_tail` 使用；`access_log_sample` 读取访问
  日志文件的末尾，而不在热路径上为每个请求的日志行另存一份。
- **对话保存在 store 中**，每个用户一个分区（`assistant.chats.<哈希>`），由助手自己的一个保存协程写入，因此对话从不等待 store
  的磁盘；没有 store 时保存在内存中，直到 fit 重启。
- **提案（I126）** 随对话保存：提案工具（`config_propose`、`reconcile_propose`、`rollback_propose`、`cache_purge_propose`）
  只加入步骤，每个步骤都与其他步骤一起在运行中的配置上检查，并记录检查时的 ETag 与版本。配置步骤只能是一种，各经自己的
  端点作为一次变更应用：补丁合并为一次 `PUT /config/text?members=`，一致性修复为一次 `POST /config/reconcile`，回滚为一次
  `POST /rollback/{n}`；缓存清除在其后执行。提案不能触及 `admin`，也不能写入密钥（`[redacted]` 只能写回原位，并恢复为原值）。
  只有级别为 `apply` 的用户在点击“应用”并在显示完整差异的对话框中再次确认后才会应用，带 `If-Match` 与所确认的修订号；过期的
  提案被拒绝并在新版本上重新提供。每次工具调用与每次应用都按当时的设置检查用户级别。
- **审计日志（I126）** 记录每次调用了工具的回答，以及每次应用、拒绝、重新提供与丢弃：用户、时间、来源、对话、技能、调用（已
  脱敏并截断）、提案的步骤、结果与版本；最多 `limits.max_audit_entries` 条，保存在 store 的 `assistant.audit` 段中。
- **页面上的草稿（I154）。** 页面工具（`read` 级的 `page_get`，`edit` 级的 `page_edit` 与 `page_revert`）在打开的页面中
  执行，而不在 fit 中：调用以 `page_call` 事件经对话的流发给面板，页面的应答经 `POST /api/m/ai/chat/page` 作为该调用的结果返回，
  与其他结果一样脱敏、受限并记入审计；对话最多等待 30 秒，浏览器离开即停止。只有当前页面声明了编辑器（页面上下文中的
  `editable`：其表单与 `.conf`/`.yaml`/`.json` 标签页所含的成员）时才提供，且从不经 MCP 提供。草稿交给页面前由 fit 检查：只含
  页面所编辑的成员，不触及 `admin`，不写入密钥（抄回的 `[redacted]` 值由页面按其原值放回），文本可解析，最多 256 KiB。页面像
  人工修改一样把它写入共享草稿，对文本运行自己的检查，标为助手所写且未保存，从不提交：页面工具不调用任何修改配置的接口，版本、
  ETag 与 `/versions` 只在人点击 **保存并应用** 时才变化，记为此人的修改。`page_revert` 把页面恢复到助手首次起草之前，人在此
  之后改过页面时拒绝。
- **技能（I127）** 是带 YAML front matter（`name`、`title`、`title_zh`、`description`、`description_zh`、`inputs`、`tools`、
  `model`、`examples`）的 Markdown，其后为提示词，最多 32 KiB；不符合技能格式的 front matter 会被拒绝并给出行号。计划中的 18 个
  内置技能嵌入在二进制中；用户添加的技能由控制台的所有用户共享，最多 64 个，与停用的内置技能一起保存在 store 的
  `assistant.skills` 段中，只有级别为 `apply` 的用户能添加、编辑、启用或停用。技能按需加载：没有技能时，系统提示列出已启用技能的
  名称与英文描述（不超过窗口的十分之一），`skill_load` 把某个技能的完整提示词交给模型；`/name`、面板的选择器或 `skill_load`
  使它成为对话的技能，此后系统提示带上其提示词（标明为 fit 自己的指令，不能推翻规则）而不再带目录。技能可用的工具为它所列、
  且用户级别与设置允许的那些，外加 `ask_user`；技能的 `model` 从启动它的那条消息起使用。
- **迁移与审查（I129）**：`migrate` 先用 `fit adapt` 的转换器，剩下的由模型完成（Traefik 完全由模型转换），合并进运行中的
  配置，成为一个提案，其 `config_propose` 步骤在 `unconverted` 中列出没有带过来的项；`security-review` 每行写一条发现
  （严重程度、成员与修复），并为可以修复的提出步骤。两者都在固定的配置集（`assistant/testdata/eval`）上评估：CI 中用记录的
  回答，`make assistant-eval` 用环境中设定的模型，从不在 CI 中运行。`config_get` 请求了配置未设置的成员时返回 null；
  rate_limit 的 `key`（`ip`、`route`、`header:Name`）是选择器，按原样读写。
- **MCP 服务器（I130）** 即 `admin.assistant.mcp`，默认关闭，位于控制台地址的 `/mcp`（包 `assistant/mcp`）：提供注册表中在 fit
  内运行的工具（不含 `ask_user` 与页面工具）、作为提示词的已启用技能，以及作为资源的配置、状态、版本、schema 与配置参考文档，
  均像发给模型时一样脱敏并受限。同一端点支持协议修订版 2026-07-28（无状态，请求头与请求体核对，`server/discover`）与
  2025-03-26 至 2025-11-25（以 `initialize` 打开会话）；`tools/call` 以 SSE 流应答，流被切断即取消调用。调用方持有 MCP 令牌，
  由控制台用户在 MCP 页创建，只显示一次，以其 256 位密钥的 SHA-256 保存在 store 的 `assistant.mcp` 段中；其级别为自身级别
  （`read` 或 `propose`）并受其用户级别限制，每次请求都检查，因此永远不会是 `apply`。提案调用向令牌唯一的待定提案加入一步，
  提案保存在其用户的一个对话中，只在工作台中应用，与所有提案相同。每个令牌的会话数、请求字节数、并发请求数与每分钟请求数
  都有上限，且只能从 `allow`（默认仅回环地址）及令牌自身的地址访问；每次调用、读取与提示词都记入审计日志，来源为 `mcp` 并带
  令牌名称。fit 的助手不调用任何外部 MCP 服务器。官方 Go MCP SDK 只用于一个测试，位于独立的模块（`test/mcpsdk`）中，
  不增加 fit 自身的依赖。
- **媒体库的工具（I152）** 经进程内的 Admin API 读取决策 032 中的媒体库、频道与播放（`media_library_search`、`media_item_get`、
  `channels_status`、`playback_sessions`），并可提议重新扫描、结束会话、轮换保存在文件中的密钥，或对条目的文件改名、移动、删除
  或写入 sidecar。这些步骤是操作而非配置：与任何一种配置变更同在一个提案中（与缓存清除一样），在配置之后按顺序以应用者的身份
  经 Admin API 的媒体接口执行，因此文件修改以该用户的 `media` 条目记入审计日志，助手不再重复记录。文件步骤带有条目的使用情况
  （引用或播放它的频道、观众），随提案与确认对话框一起显示；应用时回传所见内容的摘要（`media_tag`），不一致时重新提供提案；
  只对用户确认过正在使用的条目发送 `force`，某一步失败时其余步骤仍会完成（`partial`）。密钥、签名与播放 URL 都不会交给模型：
  推流目标的 `url` 整体视为密钥，任何带 `sig=` 的 URL 或路径无论出现在何处都会被脱敏；主体以每次启动生成的密钥做 HMAC 后发送，
  除非 `data.send_subjects` 允许原样发送。媒体工具与其他工具一样按令牌级别经 MCP 提供。技能 `vod-setup`、`channel-scheduler`、
  `library-health` 与 `playback-troubleshoot` 使用这些工具，媒体页面的“问 AI”按钮运行后三者。

- **跨集群的助手（I153）。** 在管理端（`admin.cluster`）上，控制台把管理端的 `Assistant()` 交给助手（`Options.Cluster`，
  一个只用基本类型的接口，两个包互不导入）。工具 `cluster_members`、`cluster_templates`、`cluster_rollouts`、`cluster_metrics`、
  `cluster_certs` 与 `cluster_log_tail` 读取它；读取 Admin API 的读取工具接受 `member`，经管理端与该成员的会话读取该成员（固定的读取列表，从不写入）；
  `rollout_propose`、`cluster_op_propose` 与 `drift_fix_propose` 生成发布规划（模板现状或其草稿、同步、修改、复制）或经检查的操作，
  由人在集群页面上以该页的确认启动。它们不是对话提案的步骤，“应用”从不启动它们，经 MCP 时其回答给出工作台的链接。每次调用都以用户身份进行：
  管理端的角色由管理端检查，助手的级别由注册表检查（已受角色限制），取更窄的。跨成员读取最多等待 20 秒并报告慢或离线的成员；
  成员的凭据从不出现在结果中。技能 `fleet-health`、`rollout-planner` 与 `cluster-drift` 只在管理端提供，集群页面（概览、失败的批次、
  漂移的成员）会询问它们。

## 影响

- 设置了 `admin.assistant` 时，workbench 的菜单中有“助手”模块及其功能页与设置页，每个页面的顶栏都有对话面板的按钮。
- `GET /api/m/ai/settings`、`PUT /api/m/ai/settings`、`POST /api/m/ai/providers/test`、`POST /api/m/ai/chat`、
  `POST /api/m/ai/chat/stop`、`POST /api/m/ai/chat/page`（I154）、`GET /api/m/ai/tools`、`GET /api/m/ai/conversations` 与 `GET`/`DELETE /api/m/ai/conversations/{id}`
  属于控制台，与其他模块的 API 一样需要登录与 CSRF 令牌；I126 加入 `GET /api/m/ai/proposals`、
  `GET /api/m/ai/proposals/{conversation}`、其 `POST .../apply` 与 `POST .../discard`，以及 `GET /api/m/ai/audit`，菜单中加入
  提案页与审计日志页；I127 加入 `GET`/`POST /api/m/ai/skills`、`GET`/`PUT`/`DELETE /api/m/ai/skills/{name}` 及其
  `POST .../enable` 与 `.../disable`，菜单中加入技能页；I130 加入 `GET /api/m/ai/mcp`、`POST /api/m/ai/mcp/tokens` 与
  `DELETE /api/m/ai/mcp/tokens/{id}`，菜单中加入 MCP 页。`/mcp` 也属于控制台，但以 MCP 令牌代替登录，令牌有效时其连接如登录后
  一样保持。
- 一次对话在流式输出期间占用控制台的一个连接，工具在运行期间占用控制台线程池的工作线程；`max_concurrent_chats`（4）使两者
  都保持很少。
- 保存了助手设置的 fit 写出的 store 为版本 3，旧版 fit 无法打开。这是把密钥与配置一同加密保存的代价。
- 模型客户端在监听的引擎上打开自己的连接，每个主机最多 8 个，最多 16 种传输（按连接超时与固定的证书区分），满足控制台用户
  同时发起的少量调用。
