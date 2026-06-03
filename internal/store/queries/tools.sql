-- name: ListTools :many
SELECT * FROM tools
WHERE workspace_id = $1
ORDER BY name
LIMIT $2 OFFSET $3;

-- name: ListEnabledTools :many
SELECT * FROM tools
WHERE workspace_id = $1 AND enabled = TRUE
ORDER BY name;

-- name: GetTool :one
SELECT * FROM tools WHERE id = $1 AND workspace_id = $2;

-- name: DeleteTool :execrows
DELETE FROM tools WHERE id = $1 AND workspace_id = $2;
