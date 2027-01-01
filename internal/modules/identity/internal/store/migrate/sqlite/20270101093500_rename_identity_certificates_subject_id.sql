-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

DROP INDEX identity_certificates_worker_id_idx;
ALTER TABLE identity_certificates RENAME COLUMN worker_id TO subject_id;
UPDATE identity_certificates SET subject_id = 'worker/' || subject_id;
CREATE INDEX identity_certificates_subject_id_idx ON identity_certificates (subject_id);
