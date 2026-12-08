package testfixtures

import (
	"context"
	"fmt"

	"xh-sky/server/internal/catalog"
	"xh-sky/server/internal/security"
)

func init() {
	for _, code := range []int{0, 1, 2, 3, 4, 99} {
		err := catalog.RegisterAction(fmt.Sprintf("test.effect.%d", code), catalog.RegisteredAction{
			Operation: security.Query,
			Run: func(context.Context, catalog.ActionContext) (catalog.Effect, error) {
				effect := catalog.Effect{Code: code, Message: "动作执行成功"}
				switch code {
				case 3:
					effect.Target = "sys_table"
				case 4:
					effect.UI = "notice"
				}
				return effect, nil
			},
		})
		if err != nil {
			panic(err)
		}
	}
}
