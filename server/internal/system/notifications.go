package system

import (
	"context"
	"github.com/jackc/pgx/v5"
	"xh-sky/server/internal/security"
)

type Notification struct {
	Subject, Message, Stage string
	ExecutionMessage        string
	Key, Kind, Table        string
	DocumentID, PhaseID     int64
	Recipients              []int64
}

// RecordNotificationTx is called by authorized domain services in their business transaction.
// Recipients are domain-resolved identities. This receipt does not claim external delivery.
func (s *Service) RecordNotificationTx(ctx context.Context, tx pgx.Tx, sub Subject, n Notification) error {
	actor, err := security.LoadSubject(ctx, tx, sub.UserID)
	if err != nil {
		return err
	}
	if actor.ClientID != sub.TenantID || actor.OrgID != sub.OrgID {
		return security.Deny("通知主体范围已变化")
	}
	for _, id := range n.Recipients {
		recipient, err := security.LoadSubject(ctx, tx, id)
		if err != nil {
			return err
		}
		if recipient.ClientID != sub.TenantID {
			return security.Deny("通知收件人不属于当前客户")
		}
	}
	details := map[string]any{"delivery": "local-recording", "provider": "local-recording", "request_id": n.Key}
	if n.Kind == "BUSINESS_SUBMITTED" || n.Kind == "BUSINESS_SUBMIT_FAILED" {
		details["execution_message"] = n.ExecutionMessage
	}
	if n.Kind == "TIME_RULE" {
		details["subject"] = n.Subject
		details["message"] = n.Message
		details["stage"] = n.Stage
	}
	payload := bodyJSON(details)
	_, err = tx.Exec(ctx, `insert into xhsky_c_notification(tenant_id,org_id,actor_id,event_key,kind,document_table,document_id,phase_id,recipients,payload)
 values($1,$2,$3,$4,$5,$6,$7,nullif($8,0),$9,$10) on conflict(tenant_id,event_key) do nothing`,
		sub.TenantID, sub.OrgID, sub.UserID, n.Key, n.Kind, n.Table, n.DocumentID, n.PhaseID, n.Recipients, payload)
	return err
}
