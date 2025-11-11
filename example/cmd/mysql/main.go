package main

import (
	"context"
	"database/sql"
	"log"

	"github.com/go-sql-driver/mysql"

	"github.com/mickamy/nplusone"
)

func main() {
	cfg := mysql.NewConfig()
	cfg.User = "root"
	cfg.Passwd = "password"
	cfg.Net = "tcp"
	cfg.Addr = "127.0.0.1:3306"
	cfg.DBName = "nplusone"
	cfg.AllowNativePasswords = true
	cfg.ParseTime = true
	mysqlConnector, err := mysql.NewConnector(cfg)
	if err != nil {
		log.Fatalf("mysql.NewConnector: %v", err)
	}

	ctx := context.Background()
	conn := nplusone.WrapConnector(mysqlConnector, nplusone.Config{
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
		rs, err := tx.QueryContext(ctx, `SELECT id, title FROM posts WHERE user_id = ?`, u.id)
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
