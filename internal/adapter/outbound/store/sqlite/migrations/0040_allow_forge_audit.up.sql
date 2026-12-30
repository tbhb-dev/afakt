-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- A grant of the forge port belongs to no launch.
ALTER TABLE secret_audit_events DROP CONSTRAINT secret_audit_events_part_check;
ALTER TABLE secret_audit_events ADD CONSTRAINT secret_audit_events_part_check
    CHECK (part IS NULL OR part IN ('llm-gateway', 'image-registry', 'forge-port'));
ALTER TABLE secret_audit_events DROP CONSTRAINT secret_audit_events_purpose_check;
ALTER TABLE secret_audit_events ADD CONSTRAINT secret_audit_events_purpose_check
    CHECK (purpose IS NULL OR
        purpose IN ('model-requests', 'profile-load', 'image-pull', 'pull-requests'));
ALTER TABLE secret_audit_events DROP CONSTRAINT secret_audit_events_event_grant_check;
ALTER TABLE secret_audit_events ADD CONSTRAINT secret_audit_events_event_grant_check CHECK (
    (event = 'granted') = (grant_id IS NOT NULL) AND (event = 'granted') = (part IS NOT NULL)
    AND (event = 'granted') = (purpose IS NOT NULL)
    AND (purpose IS NOT NULL AND purpose = 'model-requests') = (launch_id IS NOT NULL)
    AND (part IS NOT NULL AND part = 'image-registry') =
        (purpose IS NOT NULL AND purpose = 'image-pull')
    AND (part IS NOT NULL AND part = 'forge-port') =
        (purpose IS NOT NULL AND purpose = 'pull-requests'));
