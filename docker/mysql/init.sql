CREATE DATABASE IF NOT EXISTS nplusone;

USE nplusone;

CREATE TABLE users
(
    id   SERIAL PRIMARY KEY,
    name TEXT NOT NULL
);

CREATE TABLE posts
(
    id      SERIAL PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users (id),
    title   TEXT    NOT NULL,
    body    TEXT
);

INSERT INTO users (name)
VALUES ('Alice'),
       ('Bob'),
       ('Carol');

INSERT INTO posts (user_id, title, body)
VALUES (1, 'Post A1', '...'),
       (1, 'Post A2', '...'),
       (2, 'Post B1', '...'),
       (3, 'Post C1', '...');
