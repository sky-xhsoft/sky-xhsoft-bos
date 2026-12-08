package meta

import (
	"fmt"
	"regexp"
	"strings"
)

type NotificationText struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

var NotificationEvents = map[string]string{
	"PENDING": "approval", "WORKFLOW_APPROVED": "workflow", "BUSINESS_SUBMITTED": "workflow", "BUSINESS_SUBMIT_FAILED": "workflow", "REJECT": "workflow", "WITHDRAW": "workflow", "UNSUBMIT": "workflow", "TIME_RULE": "workflow",
	"succeeded": "job", "failed": "job", "timed_out": "job", "cancelled": "job", "unknown": "job",
}

type NotificationTemplate struct {
	Events    map[string]NotificationText `json:"events"`
	ID        int64                       `json:"id"`
	Key       string                      `json:"template_key"`
	Kind      string                      `json:"kind"`
	Subject   string                      `json:"subject"`
	Body      string                      `json:"body"`
	Recipient string                      `json:"recipient"`
	Channel   string                      `json:"channel"`
	Active    string                      `json:"isactive"`
	Version   string                      `json:"version,omitempty"`
}

type NotificationSource struct {
	ID       int64  `json:"id"`
	Key      string `json:"source_key"`
	Provider string `json:"provider_key"`
	Category string `json:"category_key"`
	Label    string `json:"label"`
	Empty    string `json:"empty_text"`
	Order    int    `json:"order_no"`
	Template int64  `json:"template_ref"`
	Active   string `json:"isactive"`
	Version  string `json:"version,omitempty"`
}

var notificationKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,79}$`)

func (s NotificationSource) Validate() error {
	if !notificationKeyPattern.MatchString(s.Key) || (s.Provider != "approval" && s.Provider != "workflow" && s.Provider != "job") || !notificationKeyPattern.MatchString(s.Category) ||
		!UIPlainText(s.Label, 120) || s.Empty != "" && !UIPlainText(s.Empty, 120) || s.Template <= 0 || (s.Active != "Y" && s.Active != "N") {
		return fmt.Errorf("通知来源、分类、文案、模板或状态无效")
	}
	return nil
}
func (t NotificationTemplate) Validate() error {
	if !notificationKeyPattern.MatchString(t.Key) || !UIPlainText(t.Subject, 200) || strings.TrimSpace(t.Body) == "" || len(t.Body) > 2000 ||
		t.Channel != "local-recording" || (t.Active != "Y" && t.Active != "N") {
		return fmt.Errorf("通知模板键、主题、正文、渠道或状态无效")
	}
	var fields *strings.Replacer
	switch t.Kind {
	case "feed":
		for event, variant := range t.Events {
			if NotificationEvents[event] == "" {
				return fmt.Errorf("模板事件未登记：%s", event)
			}
			if err := (NotificationTemplate{Key: t.Key, Kind: "feed", Subject: variant.Subject, Body: variant.Body, Channel: t.Channel, Active: t.Active}).Validate(); err != nil {
				return fmt.Errorf("事件 %s：%w", event, err)
			}
		}
		if t.Recipient != "" {
			return fmt.Errorf("通知来源的收件人由提供方确定")
		}
		fields = strings.NewReplacer("{title}", "", "{summary}", "", "{actor}", "")
	case "rule":
		if len(t.Events) != 0 {
			return fmt.Errorf("规则模板的事件在表单上绑定")
		}
		hops := strings.Split(t.Recipient, ".")
		if len(hops) > 5 {
			return fmt.Errorf("接收人路径最多五级")
		}
		for _, h := range hops {
			if !ValidIdentifier(h) {
				return fmt.Errorf("接收人路径无效")
			}
		}
		fields = strings.NewReplacer("{record}", "", "{due}", "", "{rule}", "")
	default:
		return fmt.Errorf("通知模板类型未登记")
	}
	if strings.ContainsAny(fields.Replace(t.Subject+t.Body), "{}") {
		return fmt.Errorf("通知模板含未登记字段")
	}
	return nil
}

// MessageActionHost is shared by publication and the action registry. Each
// capability accepts record IDs only from its own message service.
var MessageActionHost = map[string]string{
	"message.origin": "sys_message", "message.attachment": "sys_message",
	"notice.send-now": "sys_notice2", "message.copy-send": "sys_message",
}
