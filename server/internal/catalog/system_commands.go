package catalog

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/security"
)

type SystemCommand struct {
	Command
	Reason     string              `json:"reason"`
	Capability string              `json:"capability"`
	Required   security.Permission `json:"required"`
}

const SessionCommand = "LOGINUSER_LIST"

func SystemCommands() []SystemCommand {
	out := []SystemCommand{}
	for _, command := range Commands() {
		c := SystemCommand{Command: command, Required: security.Read}
		switch c.Name {
		case "EXPORT_SCHEMA":
			c.Status = "available"
			c.Capability = "metadata.publish"
			c.Required = security.Export
		case "RELOAD_SCHEMA":
			c.Status = "available"
			c.Capability = "metadata.publish"
		case SessionCommand:
			c.Status = "available"
			c.Capability = "permission.manage"
		case "WIKI":
			c.Status = "readonly"
		}
		out = append(out, c)
	}
	return out
}

func SystemCommandByName(name string) (SystemCommand, bool) {
	for _, c := range SystemCommands() {
		if c.Name == name {
			return c, true
		}
	}
	return SystemCommand{}, false
}

func PublishedCommands(ctx context.Context, db security.DB) ([]SystemCommand, error) {
	rows, err := db.Query(ctx, `select command_key,label,description from xhsky_meta_runtime.sys_command_binding
      where isactive='Y' order by order_no,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SystemCommand
	for rows.Next() {
		var key, label, reason string
		if err = rows.Scan(&key, &label, &reason); err != nil {
			return nil, err
		}
		cmd, ok := SystemCommandByName(key)
		if !ok {
			return nil, security.Invalid("未注册的系统命令")
		}
		cmd.Label, cmd.Reason = label, reason
		out = append(out, cmd)
	}
	return out, rows.Err()
}

func AuthorizeSystemCommand(ctx context.Context, db security.DB, s security.Subject, command SystemCommand) error {
	d, err := (security.Service{DB: db}).Authorize(ctx, s, security.Resource{Table: "sys_syscommand", ObjectID: &command.ID}, security.Query)
	if err != nil {
		return err
	}
	if !d.Allowed {
		return security.Deny("没有权限查看系统命令")
	}
	if command.Capability != "" {
		if err = security.Capability(ctx, db, s, command.Capability); err != nil {
			return err
		}
	}
	var directory int64
	err = db.QueryRow(ctx, `select directory_id from xhsky_meta_runtime.sys_command_binding where command_key=$1 and isactive='Y'`, command.Name).Scan(&directory)
	if err == pgx.ErrNoRows {
		return security.Deny("系统命令入口已停用")
	}
	if err != nil {
		return err
	}
	if err = commandDirectoryAccess(ctx, db, s, command.ID, command.Required); err != nil {
		return err
	}
	if directory != command.ID {
		return commandDirectoryAccess(ctx, db, s, directory, command.Required)
	}
	return nil
}

func commandDirectoryAccess(ctx context.Context, db security.DB, s security.Subject, directory int64, required security.Permission) error {
	rows, err := db.Query(ctx, `select gp.sqlfilter,gp.fkfilters from public.b_groupperm gp
 join public.xhsky_group_user gu on gu.group_id=gp.group_id
 join public.xhsky_group g on g.id=gp.group_id join xhsky_meta_runtime.sys_directory d on d.id=gp.sys_directory_id
 where gu.user_id=$1 and gp.sys_directory_id=$2 and (gp.permission & $3)=$3 and g.isactive
 and coalesce(g.sys_client_id,0)=$4 and d.isactive='Y'`, s.UserID, directory, int(required), s.ClientID)
	if err != nil {
		return err
	}
	grants := []security.Scope{}
	for rows.Next() {
		var raw, fks []byte
		if err = rows.Scan(&raw, &fks); err != nil {
			rows.Close()
			return err
		}
		var scope security.Scope
		var linked []security.Scope
		if json.Unmarshal(raw, &scope) != nil || json.Unmarshal(fks, &linked) != nil {
			rows.Close()
			return security.Invalid("命令范围无效")
		}
		grants = append(grants, security.Scope{Kind: "and", Terms: append([]security.Scope{scope}, linked...)})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if len(grants) == 0 {
		return security.Deny("没有系统命令目录权限")
	}
	where, args, err := security.CompileScope(security.Scope{Kind: "or", Terms: grants}, "sys_directory", "sys_directory", s, 1)
	if err != nil {
		return err
	}
	var yes bool
	err = db.QueryRow(ctx, fmt.Sprintf("select exists(select 1 from xhsky_meta_runtime.sys_directory where id=$1 AND %s)", where),
		append([]any{directory}, args...)...).
		Scan(&yes)
	if err != nil {
		return err
	}
	if !yes {
		return security.Deny("系统命令不在允许范围内")
	}
	return nil
}

func AuditSystemCommand(
	ctx context.Context, db security.DB, subject security.Subject, actor string, commandID int64, status int,
	parameters map[string]any,
) error {
	return security.AuditEvent(ctx, db, subject.UserID, "system.command", commandID, map[string]any{
		"client": subject.ClientID, "actor": actor, "status": status, "parameters": parameters,
	})
}
