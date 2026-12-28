// Package admin holds the audit trail every privileged action writes to.
package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/identity"
)

// Audit modules the baseline schema accepts.
const (
	AuditModuleIdentityAndAccess = "IDENTITY_AND_ACCESS"
	AuditModuleMedia             = "MEDIA_AND_ASSETS"
	AuditModuleNotifications     = "NOTIFICATIONS"
	AuditModuleAudit             = "AUDIT"
	AuditModuleContent           = "CONTENT"
	AuditModuleSettings          = "SETTINGS"
	AuditModuleQuestions         = "QUESTIONS"
	AuditModuleExams             = "EXAMS"
	AuditModuleStudents          = "STUDENTS"
)

// AuditEvent is one row of audit_events.
type AuditEvent struct {
	ActorAccountID  *string
	ActorRole       string
	ActorDescriptor string
	Action          string
	Module          string
	TargetType      string
	TargetID        string
	TargetRevision  *int
	Reason          string
	Metadata        map[string]any
	CorrelationID   *string
	OperationID     *string
}

// WriteAuditEvent writes an audit event inside the caller's transaction. An
// empty module records the event under AUDIT.
func WriteAuditEvent(ctx context.Context, tx pgx.Tx, event AuditEvent) error {
	if tx == nil {
		return errors.New("transaction is required for audit writing")
	}
	if event.Action == "" {
		return errors.New("audit action is required")
	}
	if event.ActorRole == "" {
		return errors.New("audit actor role is required")
	}
	if event.ActorDescriptor == "" {
		return errors.New("audit actor descriptor is required")
	}
	if event.TargetType == "" {
		return errors.New("audit target type is required")
	}
	if event.TargetID == "" {
		return errors.New("audit target ID is required")
	}
	if event.Reason == "" {
		return errors.New("audit reason is required")
	}
	if event.Module == "" {
		event.Module = AuditModuleAudit
	}

	metadataJSON := []byte("{}")
	if len(event.Metadata) > 0 {
		var err error
		metadataJSON, err = json.Marshal(event.Metadata)
		if err != nil {
			return fmt.Errorf("marshaling audit metadata: %w", err)
		}
	}

	_, err := tx.Exec(ctx, `
		INSERT INTO audit_events (
			actor_account_id, actor_role, actor_descriptor,
			action, module, target_type, target_id, target_revision,
			reason, metadata, correlation_id, operation_id
		) VALUES (
			$1, $2, $3,
			$4, $5, $6, $7, $8,
			$9, $10, $11, $12
		)
	`,
		event.ActorAccountID, event.ActorRole, event.ActorDescriptor,
		event.Action, event.Module, event.TargetType, event.TargetID, event.TargetRevision,
		event.Reason, metadataJSON, event.CorrelationID, event.OperationID,
	)
	if err != nil {
		return fmt.Errorf("writing audit event: %w", err)
	}
	return nil
}

// PrivilegedReadAudit records that an admin read something sensitive.
type PrivilegedReadAudit struct {
	Principal     identity.Principal
	CorrelationID string
	Action        string
	Module        string
	TargetType    string
	TargetID      string
	Reason        string
	Metadata      map[string]any
}

func WritePrivilegedReadAudit(ctx context.Context, tx pgx.Tx, event PrivilegedReadAudit) error {
	if err := event.Principal.Valid(); err != nil {
		return errors.New("privileged-read actor is invalid")
	}
	if strings.TrimSpace(event.Action) == "" || strings.TrimSpace(event.Module) == "" ||
		strings.TrimSpace(event.TargetType) == "" || strings.TrimSpace(event.TargetID) == "" ||
		strings.TrimSpace(event.Reason) == "" {
		return errors.New("privileged-read audit fields are required")
	}

	actorID := event.Principal.AccountID
	var correlation *string
	if strings.TrimSpace(event.CorrelationID) != "" {
		value := strings.TrimSpace(event.CorrelationID)
		correlation = &value
	}
	if event.Metadata == nil {
		event.Metadata = map[string]any{}
	}
	return WriteAuditEvent(ctx, tx, AuditEvent{
		ActorAccountID:  &actorID,
		ActorRole:       string(event.Principal.Role),
		ActorDescriptor: actorID,
		Action:          event.Action,
		Module:          event.Module,
		TargetType:      event.TargetType,
		TargetID:        event.TargetID,
		Reason:          event.Reason,
		Metadata:        event.Metadata,
		CorrelationID:   correlation,
	})
}
