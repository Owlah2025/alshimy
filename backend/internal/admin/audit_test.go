package admin

import (
	"context"
	"testing"

	"github.com/Owlah2025/alshimy/backend/internal/identity"
)

func TestWriteAuditEventRefusesIncompleteEvents(t *testing.T) {
	if err := WriteAuditEvent(context.Background(), nil, AuditEvent{Action: "A"}); err == nil {
		t.Fatal("an audit event without a transaction was accepted")
	}
}

func TestWritePrivilegedReadAuditRefusesAnInvalidActorOrMissingFields(t *testing.T) {
	ctx := context.Background()
	if err := WritePrivilegedReadAudit(ctx, nil, PrivilegedReadAudit{}); err == nil {
		t.Fatal("a privileged read without an actor was accepted")
	}
	admin := identity.Principal{
		AccountID: "a0000000-0000-4000-8000-000000000000", Role: identity.RoleAdmin,
		Status: identity.StatusActive, CredentialState: identity.CredentialActive,
	}
	for name, event := range map[string]PrivilegedReadAudit{
		"no action":      {Principal: admin, Module: AuditModuleAudit, TargetType: "ACCOUNT", TargetID: "x", Reason: "r"},
		"no module":      {Principal: admin, Action: "READ", TargetType: "ACCOUNT", TargetID: "x", Reason: "r"},
		"no target type": {Principal: admin, Action: "READ", Module: AuditModuleAudit, TargetID: "x", Reason: "r"},
		"no target":      {Principal: admin, Action: "READ", Module: AuditModuleAudit, TargetType: "ACCOUNT", Reason: "r"},
		"no reason":      {Principal: admin, Action: "READ", Module: AuditModuleAudit, TargetType: "ACCOUNT", TargetID: "x"},
	} {
		if err := WritePrivilegedReadAudit(ctx, nil, event); err == nil {
			t.Fatalf("%s: an incomplete privileged-read audit was accepted", name)
		}
	}
}
