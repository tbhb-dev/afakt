-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- The W3C traceparent of the span that accepted the launch. The span of its result
-- joins that trace, also after a restart of the server. NULL without a collector.
ALTER TABLE agent_launches ADD COLUMN traceparent text;
