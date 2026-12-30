-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The webhook receiver's secret type and grant. The grant belongs to no launch.
ALTER TABLE secrets DROP CONSTRAINT secrets_type_check;
ALTER TABLE secrets ADD CONSTRAINT secrets_type_check CHECK (type IN (
    'claude-code-oauth-token', 'codex-login', 'agy-login', 'anthropic-api-key',
    'openai-api-key', 'gemini-api-key', 'github-packages-token', 'ssh-key', 'github-app',
    'github-webhook-secret'));
ALTER TABLE secret_audit_events DROP CONSTRAINT secret_audit_events_part_check;
ALTER TABLE secret_audit_events ADD CONSTRAINT secret_audit_events_part_check
    CHECK (part IS NULL OR part IN ('llm-gateway', 'image-registry', 'webhook-receiver'));
ALTER TABLE secret_audit_events DROP CONSTRAINT secret_audit_events_purpose_check;
ALTER TABLE secret_audit_events ADD CONSTRAINT secret_audit_events_purpose_check CHECK (
    purpose IS NULL
    OR purpose IN ('model-requests', 'profile-load', 'image-pull', 'webhook-signature'));
ALTER TABLE secret_audit_events DROP CONSTRAINT secret_audit_events_event_grant_check;
ALTER TABLE secret_audit_events ADD CONSTRAINT secret_audit_events_event_grant_check CHECK (
    (event = 'granted') = (grant_id IS NOT NULL) AND (event = 'granted') = (part IS NOT NULL)
    AND (event = 'granted') = (purpose IS NOT NULL)
    AND (purpose IS NOT NULL AND purpose = 'model-requests') = (launch_id IS NOT NULL)
    AND (part IS NOT NULL AND part = 'image-registry') =
        (purpose IS NOT NULL AND purpose = 'image-pull')
    AND (part IS NOT NULL AND part = 'webhook-receiver') =
        (purpose IS NOT NULL AND purpose = 'webhook-signature'));
