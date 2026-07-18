-- name: GetUserByID :one
SELECT *
FROM users u
WHERE u.id = $1;

-- name: FindUserForLogin :one
SELECT id, username, password, email, role from users
where (email = $1 or username = $1);

-- name: FindUserForLoginByID :one
SELECT id, username, password, email, role from users
where id = $1;

-- name: CreateUser :one
insert into users (username, email, password, role)
values ($1, $2, $3, $4)
returning *;

