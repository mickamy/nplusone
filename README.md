# nplusone

`nplusone` is a lightweight Go library inspired by Ruby's [bullet](https://github.com/flyerhzm/bullet). It helps detect
**N+1 query patterns** during development by monitoring SQL activity within a transaction.

When an N+1 pattern is detected (the same normalized SQL executed multiple times with distinct argument sets), it
reports the finding or even fails the transaction depending on the configured mode.

## Features

* Detects N+1 query patterns inside a transaction
* Configurable modes: `FailOnCommit`, `WarnOnly`, `CollectOnly`
* Minimal overhead, no ORM assumptions
* Works with any `database/sql` driver (tested with `mysql` and `pgx`)

## Installation

```bash
go get github.com/mickamy/nplusone
```

## Usage Example

```go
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

	conn := nplusone.WrapConnector(stdlib.GetConnector(*cfg), nplusone.Config{
		Mode:            nplusone.FailOnCommit,
		NPlus1Threshold: 2, // number of repeated queries before reporting
		MinDistinctArgs: 2, // number of unique argument sets
		OnDetect: func(d nplusone.Detection) {
			log.Printf("N+1 detected: %+v", d)
		},
	})

	db := sql.OpenDB(conn)
	defer db.Close()

	ctx := context.Background()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		log.Fatalf("failed to begin transaction: %v", err)
	}

	if err := simulate(ctx, tx); err != nil {
		log.Fatalf("simulate: %v", err)
	}

	if err := tx.Commit(); err != nil {
		log.Printf("commit: %v", err)
	}
}

func simulate(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, name FROM users`)
	if err != nil {
		return err
	}
	defer rows.Close()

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
		rs.Close()
	}
	return nil
}
```

When `FailOnCommit` mode is used, committing a transaction that triggered an N+1 pattern will return
`ErrNPlusOneDetected`.

## Config

```go
type Config struct {
    Mode            Mode // FailOnCommit, WarnOnly, or CollectOnly
    NPlus1Threshold int  // minimum count to trigger detection
    MinDistinctArgs int  // minimum unique argument sets
    OnDetect        func (Detection) // optional callback
}
```

### Modes

| Mode           | Behavior                                                |
|----------------|---------------------------------------------------------|
| `FailOnCommit` | Fails the transaction commit with `ErrNPlusOneDetected` |
| `WarnOnly`     | Logs warnings but allows commit                         |
| `CollectOnly`  | Silent mode for metrics collection                      |

## Example Output

```
2025/11/11 14:42:17 N+1 detected: {TxID:1731300134916863000 Findings:[{NormalizedSQL:SELECT id, title FROM posts WHERE user_id = ? Count:3 DistinctArgs:2}]}
2025/11/11 14:42:17 commit: nplusone: N+1 suspected in transaction
```

## License

[MIT](./LICENSE)
