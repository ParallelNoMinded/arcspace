package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		fmt.Println("NO DATABASE_URL")
		os.Exit(1)
	}
	fmt.Printf("DSN: %s...\n", dsn[:50])

	ctx := context.Background()

	// Test 1: pgx.Connect direct
	fmt.Println("\n=== Test 1: pgx.Connect direct ===")
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		fmt.Printf("FAIL: %v\n", err)
	} else {
		fmt.Println("OK: connected")
		var val int
		err = conn.QueryRow(ctx, "SELECT 1").Scan(&val)
		if err != nil {
			fmt.Printf("FAIL SELECT 1: %v\n", err)
		} else {
			fmt.Printf("OK: SELECT 1 = %d\n", val)
		}
		conn.Close(ctx)
	}

	// Test 2: pgx.ConnectConfig with SimpleProtocol
	fmt.Println("\n=== Test 2: pgx.ConnectConfig SimpleProtocol ===")
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		fmt.Printf("FAIL parse: %v\n", err)
	} else {
		cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
		cfg.StatementCacheCapacity = 0
		cfg.DescriptionCacheCapacity = 0
		conn2, err := pgx.ConnectConfig(ctx, cfg)
		if err != nil {
			fmt.Printf("FAIL: %v\n", err)
		} else {
			fmt.Println("OK: connected")
			var cnt int
			err = conn2.QueryRow(ctx, "SELECT COUNT(*) FROM normative_tasks").Scan(&cnt)
			if err != nil {
				fmt.Printf("FAIL COUNT: %v\n", err)
			} else {
				fmt.Printf("OK: count = %d\n", cnt)
			}
			conn2.Close(ctx)
		}
	}

	// Test 3: pgxpool with our config
	fmt.Println("\n=== Test 3: pgxpool ===")
	pCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		fmt.Printf("FAIL parse: %v\n", err)
	} else {
		pCfg.MaxConns = 5
		pCfg.MinConns = 0
		pCfg.MaxConnIdleTime = 5 * time.Minute
		pCfg.MaxConnLifetime = 30 * time.Minute
		pCfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
		pCfg.ConnConfig.StatementCacheCapacity = 0
		pCfg.ConnConfig.DescriptionCacheCapacity = 0

		pool, err := pgxpool.NewWithConfig(ctx, pCfg)
		if err != nil {
			fmt.Printf("FAIL pool: %v\n", err)
		} else {
			fmt.Println("OK: pool created")
			err = pool.Ping(ctx)
			if err != nil {
				fmt.Printf("FAIL ping: %v\n", err)
			} else {
				fmt.Println("OK: ping")
				qCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				rows, err := pool.Query(qCtx, "SELECT COUNT(*) FROM normative_tasks")
				cancel()
				if err != nil {
					fmt.Printf("FAIL query: %v\n", err)
				} else {
					var cnt int
					for rows.Next() {
						rows.Scan(&cnt)
					}
					rows.Close()
					fmt.Printf("OK: count = %d\n", cnt)
				}
			}
			pool.Close()
		}
	}

	fmt.Println("\nDONE")
}
