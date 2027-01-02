-- +goose Up
-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- A launch belongs to an agent task. A task can have more than one launch, one after
-- another, and at most one of them runs. An ended launch that another one continues has
-- that one's ID. The task is recorded after its first launch in one transaction, so its
-- key is checked at the commit. A launch from before tasks has none, and NULL there.
ALTER TABLE agent_launches ADD COLUMN agent_task_id TEXT
    CONSTRAINT agent_launches_agent_task_id_fkey REFERENCES agent_tasks (id)
    DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE agent_launches ADD COLUMN continued_by_agent_launch_id TEXT
    CONSTRAINT agent_launches_continued_by_agent_launch_id_fkey REFERENCES agent_launches (id);

CREATE UNIQUE INDEX agent_launches_agent_task_id_key ON agent_launches (agent_task_id)
    WHERE state = 'running';
CREATE INDEX agent_launches_agent_task_id_idx ON agent_launches (agent_task_id);
CREATE INDEX agent_launches_continued_by_agent_launch_id_idx
    ON agent_launches (continued_by_agent_launch_id);
