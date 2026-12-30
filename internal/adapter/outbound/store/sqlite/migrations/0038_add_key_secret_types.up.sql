-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

ALTER TABLE secrets DROP CONSTRAINT secrets_type_check;
ALTER TABLE secrets ADD CONSTRAINT secrets_type_check CHECK (type IN (
    'claude-code-oauth-token', 'codex-login', 'agy-login', 'anthropic-api-key',
    'openai-api-key', 'gemini-api-key', 'github-packages-token', 'ssh-key', 'github-app'));
