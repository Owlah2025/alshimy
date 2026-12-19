-- Reverts 0001_baseline: removes every object it created.

DROP TABLE IF EXISTS
    public.accounts,
    public.audit_events,
    public.bootstrap_operations,
    public.identity_action_secrets,
    public.identity_security_events,
    public.media_asset_versions,
    public.media_assets,
    public.media_auto_enhancement_recovery,
    public.media_callback_receipts,
    public.media_copy_jobs,
    public.media_outbox_dispatches,
    public.media_thumbnail_cleanup,
    public.media_thumbnail_variants,
    public.outbox_events,
    public.outbox_protected_payloads,
    public.password_credentials,
    public.processing_attempts,
    public.scan_attempts,
    public.session_credentials,
    public.sessions,
    public.transactional_email_activation,
    public.transactional_email_attempts,
    public.transactional_email_deliveries,
    public.upload_intents,
    public.validation_attempts,
    public.video_renditions
    CASCADE;

DROP FUNCTION IF EXISTS public.accounts_reject_role_change();
DROP FUNCTION IF EXISTS public.audit_events_reject_mutation();
DROP FUNCTION IF EXISTS public.identity_action_secrets_enforce_lifecycle();
DROP FUNCTION IF EXISTS public.immutable_evidence_reject_mutation();
DROP FUNCTION IF EXISTS public.media_asset_versions_enforce_immutability();
DROP FUNCTION IF EXISTS public.session_credentials_enforce_immutability();
DROP FUNCTION IF EXISTS public.thumbnail_variants_immutable();
DROP FUNCTION IF EXISTS public.upload_intents_enforce_immutability();

DROP TYPE IF EXISTS public.account_role;
DROP TYPE IF EXISTS public.account_status;
DROP TYPE IF EXISTS public.audit_module;
DROP TYPE IF EXISTS public.credential_state;
DROP TYPE IF EXISTS public.media_asset_kind;
DROP TYPE IF EXISTS public.media_asset_version_state;
DROP TYPE IF EXISTS public.media_asset_visibility;
DROP TYPE IF EXISTS public.media_processing_attempt_kind;
DROP TYPE IF EXISTS public.media_processing_state;
DROP TYPE IF EXISTS public.media_scan_outcome;
DROP TYPE IF EXISTS public.media_validation_outcome;
DROP TYPE IF EXISTS public.session_credential_state;
DROP TYPE IF EXISTS public.session_revocation_reason;
DROP TYPE IF EXISTS public.session_state;
