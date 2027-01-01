-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

ALTER TABLE identity_certificates RENAME COLUMN worker_id TO subject_id;
UPDATE identity_certificates SET subject_id = 'worker/' || subject_id;
ALTER INDEX identity_certificates_worker_id_idx RENAME TO identity_certificates_subject_id_idx;
