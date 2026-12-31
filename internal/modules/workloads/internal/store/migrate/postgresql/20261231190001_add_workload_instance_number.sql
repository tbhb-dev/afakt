-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- number counts the instances of one workload from 1. It never changes, and no
-- later instance gets it again, which makes it the fence against an old
-- instance. It isn't reservation_no, which counts the reservations of a
-- workload, and it isn't one of the control numbers of a worker. It's null only
-- until the two files that follow have run.
ALTER TABLE workload_instances ADD COLUMN number bigint
    CONSTRAINT workload_instances_number_check CHECK (number >= 1);
