-- name: SchemaVersion :one
SELECT coalesce(max(version_id), 0)::bigint AS version
FROM goose_db_version;
