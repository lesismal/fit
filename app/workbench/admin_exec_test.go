package workbench

import (
	"io/fs"
	"strings"
	"testing"
)

// TestAssistantAdminExecPanel: the panel draws admin_exec's Admin API request as its own card — the method, the path,
// the query, the member and the body (monospace, folded) — with the same confirm and cancel endpoints as a config
// write, and once it is decided the status the API answered and the result, which the conversation keeps, so a reload
// or a reconnect shows it again. Both languages word it.
func TestAssistantAdminExecPanel(t *testing.T) {
	src, err := fs.ReadFile(Pages(), "ai/panel.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	for _, want := range []string{
		"function isExec(w) { return w.tool === 'admin_exec'; }",
		"function execCard(w) {",
		"if (isExec(w)) return execCard(w);",
		"if (isExec(w)) {\n            add(execCard(w));",
		"if (c.write) { if (!T) T = turn(); T.write(c.write); }",
		"h('div.ai-exec__req', h('code', w.method || ''), ' ', h('code', w.path || ''))",
		"t('p.execQuery')",
		"t('p.execMember', { member: w.member })",
		"t('p.execBody', { format: w.body_format || 'text' })",
		"h('pre.ai-pre', w.body)",
		"t('p.execIfMatch', { etag: w.if_match })",
		"h('pre.ai-pre', w.result)",
		"h('code.small', excerpt(w.result, 160))",
		"function excerpt(s, n) {",
		"t('p.execDone', { status: status, summary: s })",
		"pending ? writeDecision(w) : null",
		"UI.icon('terminal')",
		"'/api/writes/' + encodeURIComponent(w.id) + '/' + action",
		"body.etag = w.base_etag || ''",
		"case 'confirm': T.write(ev.write); break;",
		"'p.execTitle': 'Admin API request'",
		"'p.execTitle': '管理 API 请求'",
		"'p.execWait': 'Nothing has been sent yet",
		"'p.execWait': '尚未发送任何请求",
		"'p.execDone': 'The Admin API answered {status}: {summary}'",
		"'p.execDone': '管理 API 返回 {status}：{summary}'",
		"'tool.admin_exec': 'Admin API request'",
		"'tool.admin_exec': '管理 API 请求'",
		"skill: 'admin-ops', message: t('p.execAsk')",
		"inputs: { error: [w.error || '', w.result || ''].filter(Boolean).join(': ') }",
		"'p.execAsk': 'Explain this failure and what to do about it.'",
		"'p.execAsk': '解释这次失败以及应如何处理。'",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("ai/panel.js lacks %q", want)
		}
	}
	css, err := fs.ReadFile(Pages(), "ai/ai.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(css), ".ai-exec__req") {
		t.Error("ai/ai.css lacks .ai-exec__req, the request card's method and path")
	}
}

// TestAssistantAdminExecFunctions: the Functions page describes admin_exec in both languages: what it sends, that a GET
// runs at once, that a change waits for Apply, the paths it is refused for, and on a manager the member it runs on.
func TestAssistantAdminExecFunctions(t *testing.T) {
	src, err := fs.ReadFile(Pages(), "ai/functions.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	for _, want := range []string{
		"['t.admin_exec', 'Calls fit\\'s Admin API in process with one request",
		"A GET changes nothing and runs at once; any other method waits for your Apply on the card, and runs once.",
		"paths that issue or revoke tokens, change the API\\'s own listener or tunnel, import or export a whole config, or change a manager\\'s records",
		"On a manager, member runs the request on that member\\'s Admin API instead: a GET needs a viewer of the member, any other method its admin, and a write only while",
		"以一条请求在进程内调用 fit 的管理 API",
		"GET 不做改动、立即执行；其他方法会等待你在确认卡上点“应用”，且只执行一次。",
		"签发或吊销令牌、修改管理 API 自身的监听或隧道、导入或导出整份配置、修改管理端对节点的记录",
		"在管理端上，member 让请求改在成员的 Admin API 上执行：GET 需要该成员上的查看者角色，其他方法需要其管理员角色；写入还要求管理端可写其成员",
		"专用工具能读的先用专用工具",
		"['why.needs the level write', 'needs the level write', '需要 write 级别']",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("ai/functions.js lacks %q", want)
		}
	}
}

// TestAssistantAdminExecAudit: the Audit log page filters exec entries and shows each one's method, path, member and
// status, and words the kind, the column and the note in both languages.
func TestAssistantAdminExecAudit(t *testing.T) {
	src, err := fs.ReadFile(Pages(), "ai/audit.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	for _, want := range []string{
		"['k.exec', 'exec', '执行']",
		"['exec', t('k.exec')]",
		"['au.exec', 'Admin API', '管理 API']",
		"['au.member', 'member: {member}', '成员：{member}']",
		"['au.status', 'status', '状态码']",
		"function requested(e) {",
		"if (e.kind !== 'exec') return '—';",
		"UI.badge(e.method || '', e.method === 'GET' ? 'ok' : 'warn', true), ' ', h('code.small', e.path || '')",
		"e.query ? h('div.small.muted', h('code.small', e.query)) : null",
		"t('au.member', { member: e.member })",
		"t('au.status'), ' ', UI.badge(String(e.status)",
		"{ label: t('au.exec'), render: requested },",
		"var skill = e.kind === 'exec' ? 'admin-ops' : 'explain';",
		"each Admin API request made, or confirmed, cancelled or failed, with its method, path, member and status",
		"每次管理 API 请求的完成、确认、取消或失败及其方法、路径、成员与状态码",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("ai/audit.js lacks %q", want)
		}
	}
}
