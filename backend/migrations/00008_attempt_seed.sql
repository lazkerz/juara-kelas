-- +goose Up
ALTER TABLE t_attempts ADD COLUMN seed bigint;

-- +goose Down
ALTER TABLE t_attempts DROP COLUMN seed;
