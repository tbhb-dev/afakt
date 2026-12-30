-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- When the server last found that the worker takes no work from its task queue.
-- Only a poll later than this clears it.
ALTER TABLE workers ADD COLUMN not_polling_since timestamptz;
