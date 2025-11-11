package main

import (
	"context"
	"database/sql"
	"log"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/mickamy/nplusone"
)

const dsn = "postgres://postgres:password@localhost:5432/nplusone?sslmode=disable"

func main() {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		log.Fatalf("failed to parse config: %s", err)
	}
	ctx := context.Background()
	conn := nplusone.WrapConnector(stdlib.GetConnector(*cfg), nplusone.Config{
		Mode:            nplusone.FailOnCommit,
		NPlus1Threshold: 2,
		MinDistinctArgs: 2,
		OnDetect: func(detection nplusone.Detection) {
			log.Printf("detection: %+v", detection)
		},
	})
	db := sql.OpenDB(conn)
	defer func(db *sql.DB) {
		_ = db.Close()
	}(db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		log.Fatalf("failed to begin transaction: %s", err)
	}

	if err := simulate(ctx, tx); err != nil {
		log.Fatalf("simulate N+1: %v", err)
	}

	if err := tx.Commit(); err != nil {
		log.Fatalf("commit: %v", err)
	}
}

func simulate(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, name FROM users`)
	if err != nil {
		return err
	}
	defer func(rows *sql.Rows) {
		_ = rows.Close()
	}(rows)

	type user struct {
		id   int
		name string
	}
	var users []user
	for rows.Next() {
		var u user
		if err := rows.Scan(&u.id, &u.name); err != nil {
			return err
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, u := range users {
		rs, err := tx.QueryContext(ctx, `SELECT id, title FROM posts WHERE user_id = $1`, u.id)
		if err != nil {
			return err
		}
		for rs.Next() {
			var id int
			var title string
			_ = rs.Scan(&id, &title)
		}
		_ = rs.Close()
	}
	return nil
}
