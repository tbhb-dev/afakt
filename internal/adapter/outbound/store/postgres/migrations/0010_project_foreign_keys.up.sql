-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- projects now exists, despite the notes in 0003 and 0004. A later migration validates these keys.
DO $$ BEGIN
    IF NOT EXISTS (SELECT FROM pg_constraint WHERE conrelid = 'workloads'::regclass AND conname = 'workloads_project_id_fkey') THEN
        ALTER TABLE workloads ADD CONSTRAINT workloads_project_id_fkey FOREIGN KEY (project_id) REFERENCES projects (id) NOT VALID;
        ALTER TABLE workspaces ADD CONSTRAINT workspaces_project_id_fkey FOREIGN KEY (project_id) REFERENCES projects (id) NOT VALID;
    END IF;
END $$;
