-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The digest of the image of a start. NULL means that nobody has looked it up,
-- and no worker then boots it. The workload's spec keeps what its caller wrote.
ALTER TABLE workload_starts ADD COLUMN image_digest TEXT
    CONSTRAINT workload_starts_image_digest_check CHECK (length(image_digest) = 71 AND image_digest GLOB 'sha256:*' AND substr(image_digest, 8) NOT GLOB '*[^0-9a-f]*');
