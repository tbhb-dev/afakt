-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns
-- $1 is the path of a sign-in's ID without the ID, as a certificate's entry has it.
SELECT id, signed_in_at, key_sha256, computer_name,
    (SELECT max(valid_until) FROM identity_certificates
        WHERE subject_id = $1 || CAST(af_sign_ins.id AS text))
FROM af_sign_ins
