-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- An image-pull grant belongs to no launch.
ALTER TABLE secret_audit_events
    DROP CONSTRAINT secret_audit_events_part_check,
    DROP CONSTRAINT secret_audit_events_purpose_check,
    ADD CONSTRAINT secret_audit_events_part_check
        CHECK (part IN ('llm-gateway', 'image-registry')) NOT VALID,
    ADD CONSTRAINT secret_audit_events_purpose_check
        CHECK (purpose IN ('model-requests', 'profile-load', 'image-pull')) NOT VALID;
