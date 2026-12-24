-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- A profile-load grant belongs to no launch.
ALTER TABLE secret_audit_events
    DROP CONSTRAINT secret_audit_events_purpose_check,
    DROP CONSTRAINT secret_audit_events_event_grant_check,
    ADD CONSTRAINT secret_audit_events_purpose_check
        CHECK (purpose IN ('model-requests', 'profile-load')) NOT VALID,
    -- Without IS NOT NULL, the last line is NULL for an entry without a purpose,
    -- which a CHECK passes, so that such an entry could name a launch.
    ADD CONSTRAINT secret_audit_events_event_grant_check CHECK (
        (event = 'granted') = (grant_id IS NOT NULL) AND (event = 'granted') = (part IS NOT NULL)
        AND (event = 'granted') = (purpose IS NOT NULL)
        AND (purpose IS NOT NULL AND purpose = 'model-requests') = (launch_id IS NOT NULL)) NOT VALID;
