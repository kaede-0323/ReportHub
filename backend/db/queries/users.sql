-- name: GetUserByEmail :one
SELECT id, email, password, is_admin, created_at
FROM users
WHERE email = lower($1)
LIMIT 1;

-- name: CreateUser :one
INSERT INTO users (email, password, is_admin)
VALUES (lower($1), $2, $3)
RETURNING id, email, password, is_admin, created_at;

-- name: GetUserByID :one
SELECT id, email, password, is_admin, created_at
FROM users
WHERE id = $1
LIMIT 1;
