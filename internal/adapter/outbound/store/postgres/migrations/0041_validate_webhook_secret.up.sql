-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

ALTER TABLE secrets VALIDATE CONSTRAINT secrets_type_check;
ALTER TABLE secret_audit_events
    VALIDATE CONSTRAINT secret_audit_events_part_check,
    VALIDATE CONSTRAINT secret_audit_events_purpose_check,
    VALIDATE CONSTRAINT secret_audit_events_event_grant_check;
