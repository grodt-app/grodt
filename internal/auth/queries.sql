-- The fixed statements of internal/auth's sessions, setup code and users: make sqlc writes
-- the package q from them and the migrations.

-- name: SessionUser :one
SELECT u.id, u.username, u.home_currency, u.time_zone, u.locale, s.last_used_at
FROM sessions s JOIN users u ON u.id = s.user_id
WHERE s.token_hash = sqlc.arg(token_hash);

-- name: TouchSession :exec
UPDATE sessions SET last_used_at = sqlc.arg(last_used_at) WHERE token_hash = sqlc.arg(token_hash);

-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, last_used_at)
VALUES (sqlc.arg(token_hash), sqlc.arg(user_id), sqlc.arg(last_used_at));

-- name: InsertSetupCode :execrows
INSERT INTO setup_code (code_hash) SELECT sqlc.arg(code_hash) WHERE NOT EXISTS (SELECT 1 FROM users)
ON CONFLICT (only_row) DO UPDATE SET code_hash = excluded.code_hash;

-- name: UsersExist :one
SELECT EXISTS (SELECT 1 FROM users);

-- name: SetupCodeHash :one
SELECT code_hash FROM setup_code;

-- name: DeleteSetupCode :exec
DELETE FROM setup_code;

-- name: UserByUsername :one
SELECT id, username, home_currency, time_zone, locale, password_hash FROM users
WHERE lower(username) = lower(sqlc.arg(username));

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = sqlc.arg(token_hash);

-- name: UpdateMe :one
UPDATE users SET username = coalesce(sqlc.narg(username), username),
	home_currency = coalesce(sqlc.narg(home_currency), home_currency),
	time_zone = coalesce(sqlc.narg(time_zone), time_zone), locale = coalesce(sqlc.narg(locale), locale)
WHERE id = sqlc.arg(id) RETURNING username, home_currency, time_zone, locale;

-- name: PasswordHash :one
SELECT password_hash FROM users WHERE id = sqlc.arg(id);

-- name: SetPassword :exec
UPDATE users SET password_hash = sqlc.arg(password_hash) WHERE id = sqlc.arg(id);

-- name: DeleteOtherSessions :exec
DELETE FROM sessions WHERE user_id = sqlc.arg(user_id) AND token_hash <> sqlc.arg(token_hash);

-- name: CreateUser :exec
INSERT INTO users (id, username, password_hash, locale)
VALUES (sqlc.arg(id), sqlc.arg(username), sqlc.arg(password_hash), sqlc.arg(locale));

-- name: ResetPassword :one
UPDATE users SET password_hash = sqlc.arg(password_hash) WHERE lower(username) = lower(sqlc.arg(username))
RETURNING CAST(id AS TEXT);

-- name: DeleteUserSessions :exec
DELETE FROM sessions WHERE user_id = sqlc.arg(user_id);

-- name: DeleteExpiredSessions :execrows
DELETE FROM sessions WHERE last_used_at < sqlc.arg(now);

-- name: UserLocale :one
SELECT locale FROM users WHERE id = sqlc.arg(id);

-- name: UserTimeZone :one
SELECT time_zone FROM users WHERE id = sqlc.arg(id);

-- name: UserIDs :many
SELECT CAST(id AS TEXT) FROM users;
