-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns
-- excluded.updated_at is the column's default, which is the database's clock.
INSERT INTO af_sign_ins (id, created_at, signed_in_at, key_sha256, computer_name)
VALUES ($1, $2, $2, $3, $4)
ON CONFLICT (id) DO UPDATE SET signed_in_at = excluded.signed_in_at,
    key_sha256 = excluded.key_sha256, computer_name = excluded.computer_name,
    updated_at = excluded.updated_at
