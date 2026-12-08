package app

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/meta"
	"xh-sky/server/internal/security"
	"xh-sky/server/internal/system"
)

// Ported BeanShell actions from migration 0840. The original scripts call
// QueryEngine / the monitor plugin; here each one reuses the C message service, which
// keeps the rules, row scope and replay keys of the former hard-coded buttons.
//   - u_message_origobj     触发对象: code 5 → window.location to EVENTINFO "<table>_<id>".
//   - u_message_downloadatt 下载附件: code 4 → open ATTACHURL; none → “没有附件”.
//   - u_notice2_sendnow     立刻发送: Notice2MessageProcess.createMessageAndSend.
//   - u_message_copysend    立刻发送: MessageDispatcher.copyAndSend (list, selected rows).
//
// The action registry is process-wide; handlers use the App built last (one per process,
// several in tests against the same database).
var legacyActionApp atomic.Pointer[App]

func init() {
	app := func() *App { return legacyActionApp.Load() }
	one := func(c catalog.ActionContext) (int64, error) {
		if len(c.IDs) != 1 {
			return 0, security.Invalid("请先打开一条记录")
		}
		return c.IDs[0], nil
	}
	// The C service runs inside the action's transaction (savepoints), as its own routes do.
	run := func(ctx context.Context, c catalog.ActionContext) (context.Context, system.Subject, error) {
		if tx, ok := c.DB.(pgx.Tx); ok {
			ctx = system.WithTx(ctx, tx)
		}
		if app() == nil {
			return ctx, system.Subject{}, security.Invalid("服务尚未就绪")
		}
		sub, err := app().System.ResolveSubject(ctx, c.Subject.UserID)
		return ctx, sub, systemError(err)
	}
	link := func(attachment bool) func(context.Context, catalog.ActionContext) (catalog.Effect, error) {
		return func(ctx context.Context, c catalog.ActionContext) (catalog.Effect, error) {
			id, err := one(c)
			if err != nil {
				return catalog.Effect{}, err
			}
			ctx, sub, err := run(ctx, c)
			if err != nil {
				return catalog.Effect{}, err
			}
			out, err := app().System.MessageLink(ctx, sub, id, attachment)
			if err != nil {
				return catalog.Effect{}, systemError(err)
			}
			switch {
			case out["kind"] == "object":
				return catalog.Effect{Code: catalog.EffectOpenRecord, Target: fmt.Sprintf("%v/%v", out["table"], out["record_id"])}, nil
			case out["download_url"] != nil:
				return catalog.Effect{Code: catalog.EffectDownload, Target: fmt.Sprint(out["download_url"])}, nil
			}
			return catalog.Effect{Code: 4, UI: "notice", Message: fmt.Sprint(out["message"])}, nil
		}
	}
	register := func(key, legacy string, handler catalog.RegisteredAction) {
		handler.Host = meta.MessageActionHost[key]
		handler.RefreshLink = handler.Operation == security.Query
		must(catalog.RegisterAction(key, handler))
		must(catalog.RegisterAction("legacy."+legacy, handler))
	}
	register("message.origin", "u_message_origobj", catalog.RegisteredAction{Operation: security.Query, Run: link(false)})
	register("message.attachment", "u_message_downloadatt", catalog.RegisteredAction{Operation: security.Query, Run: link(true)})
	register("notice.send-now", "u_notice2_sendnow", catalog.RegisteredAction{Operation: security.Modify,
		Run: func(ctx context.Context, c catalog.ActionContext) (catalog.Effect, error) {
			id, err := one(c)
			if err != nil {
				return catalog.Effect{}, err
			}
			ctx, sub, err := run(ctx, c)
			if err != nil {
				return catalog.Effect{}, err
			}
			var version int64
			if err = c.DB.QueryRow(ctx, "select version from sys_notice2 where id=$1", id).Scan(&version); err != nil {
				return catalog.Effect{}, security.Invalid("通知单不存在")
			}
			out, err := app().System.NoticeAction(ctx, sub, id, version, "send-now", "action:"+c.RequestKey)
			if err != nil {
				return catalog.Effect{}, systemError(err)
			}
			return catalog.Effect{Code: 1, Message: fmt.Sprintf("已生成发送记录 #%v（本地记录，不经短信网关）", out["message_id"])}, nil
		}})
	// Copying a message needs the 作废 (V) right, as the former 立刻发送 button did.
	register("message.copy-send", "u_message_copysend", catalog.RegisteredAction{Operation: security.Void,
		Run: func(ctx context.Context, c catalog.ActionContext) (catalog.Effect, error) {
			if len(c.IDs) == 0 {
				return catalog.Effect{}, security.Invalid("请勾选要发送的行")
			}
			ctx, sub, err := run(ctx, c)
			if err != nil {
				return catalog.Effect{}, err
			}
			versions := make([]int64, len(c.IDs))
			for i, id := range c.IDs {
				if err = c.DB.QueryRow(ctx, "select version from sys_message where id=$1", id).Scan(&versions[i]); err != nil {
					return catalog.Effect{}, security.Invalid("消息不存在")
				}
			}
			out, err := app().System.CopyMessages(ctx, sub, c.IDs, versions, "action:"+c.RequestKey)
			if err != nil {
				return catalog.Effect{}, systemError(err)
			}
			return catalog.Effect{Code: 1, Message: fmt.Sprintf("已复制并受理 %d 条本地发送请求", len(out))}, nil
		}})
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
