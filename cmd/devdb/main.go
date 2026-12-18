// 本地联调用的嵌入式 PostgreSQL：固定端口 55432、数据目录持久化，不依赖 Docker。
// 用完可 Ctrl-C；数据留在 ~/Library/Application Support/zhichang-devdb。
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Felix2yu/zhichang/migrations"
)

const (
	port = 55432
	dsn  = "postgres://postgres:postgres@127.0.0.1:55432/zhichang?sslmode=disable"
)

func main() {
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	data := filepath.Join(base, "zhichang-devdb")
	if err := os.MkdirAll(data, 0o755); err != nil {
		panic(err)
	}
	db := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
		Version(embeddedpostgres.V18).
		Port(port).
		Username("postgres").
		Password("postgres").
		Database("zhichang").
		Encoding("UTF8").
		CachePath(filepath.Join(cache, "zhichang", "testdb-cache")).
		RuntimePath(filepath.Join(data, "runtime")).
		DataPath(filepath.Join(data, "pgdata")).
		Logger(io.Discard))
	if err := db.Start(); err != nil {
		panic(err)
	}
	if err := migrate(); err != nil {
		panic(err)
	}
	fmt.Printf("ready: %s (data: %s)\n", dsn, data)
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	<-ch
	_ = db.Stop()
}

func migrate() error {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	applied := map[string]bool{}
	var hasTable bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.schema_migrations') IS NOT NULL`).Scan(&hasTable); err != nil {
		return err
	}
	if hasTable {
		rows, err := pool.Query(ctx, `SELECT version FROM schema_migrations`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				rows.Close()
				return err
			}
			applied[v] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}

	files, err := migrations.Files()
	if err != nil {
		return err
	}
	for _, f := range files {
		if applied[f.Version] {
			continue
		}
		sql := strings.ReplaceAll(f.SQL, "CREATE EXTENSION IF NOT EXISTS timescaledb;", "")
		sql = strings.ReplaceAll(sql, "SELECT create_hypertable('samples', by_range('start_time', INTERVAL '1 month'), if_not_exists => true, migrate_data => true);", "")
		if err := execScript(ctx, pool, sql); err != nil {
			return fmt.Errorf("%s: %w", f.Version, err)
		}
		if _, err := pool.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ($1) ON CONFLICT DO NOTHING", f.Version); err != nil {
			return err
		}
	}
	return nil
}

func execScript(ctx context.Context, pool *pgxpool.Pool, script string) error {
	c, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer c.Release()
	pc := c.Conn().PgConn()
	if _, err := pc.Exec(ctx, "BEGIN").ReadAll(); err != nil {
		return err
	}
	if _, err := pc.Exec(ctx, script).ReadAll(); err != nil {
		_, _ = pc.Exec(ctx, "ROLLBACK").ReadAll()
		return err
	}
	_, err = pc.Exec(ctx, "COMMIT").ReadAll()
	return err
}
