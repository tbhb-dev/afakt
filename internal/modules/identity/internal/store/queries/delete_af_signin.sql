-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns
DELETE FROM af_sign_ins WHERE id = $1 RETURNING computer_name
