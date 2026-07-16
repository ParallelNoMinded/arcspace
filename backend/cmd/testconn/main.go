package main

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	dsn := "postgresql://postgres.pzjnqwyeqjugbmvacpok:a1n2d3r4e5i6@aws-0-eu-west-3.pooler.supabase.com:6543/postgres?sslmode=require"
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		fmt.Printf("parse error: %v\n", err)
		return
	}
	config.MaxConns = 3
	config.MinConns = 0
	config.MaxConnIdleTime = 5 * time.Second
	config.MaxConnLifetime = 30 * time.Minute
	config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		fmt.Printf("pool creation error: %v\n", err)
		return
	}
	defer pool.Close()

	start := time.Now()
	err = pool.Ping(context.Background())
	fmt.Printf("Ping: %v (after %v)\n", err, time.Since(start))

	start = time.Now()
	rows, err := pool.Query(context.Background(), "SELECT id FROM normative_tasks ORDER BY id")
	fmt.Printf("Query start: %v (after %v)\n", err, time.Since(start))
	if err != nil {
		return
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		count++
	}
	if err := rows.Err(); err != nil {
		fmt.Printf("Rows error: %v (got %d)\n", err, count)
	} else {
		fmt.Printf("Got %d rows\n", count)
	}
}
