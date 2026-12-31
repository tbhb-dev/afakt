-- SPDX-License-Identifier: Apache-2.0
-- Copyright Tony Burns

-- +goose Up
-- number counts the instances of one workload from 1. It never changes, and no
-- later instance gets it again, which makes it the fence against an old
-- instance. It isn't reservation_no, which counts the reservations of a
-- workload, and it isn't one of the control numbers of a worker. SQLite adds no
-- NOT NULL column without a default. The server always gives a number, and the
-- unique index refuses a second instance that falls back to this one.
ALTER TABLE workload_instances ADD COLUMN number INTEGER NOT NULL DEFAULT 1
    CONSTRAINT workload_instances_number_check CHECK (number >= 1);
