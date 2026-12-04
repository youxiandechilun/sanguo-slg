package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"sanguo-server/internal/formation"
	"sanguo-server/internal/game"
	"sanguo-server/internal/monitoring"
	"sanguo-server/internal/operations"
)

type privateOperations struct {
	server   *http.Server
	listener net.Listener
	reports  *sql.DB
	metrics  *monitoring.Collector
}

func startPrivateOperations(service *operations.Service, backend *formation.Backend, dsn string) (*privateOperations, error) {
	addr, key, operator := os.Getenv("GAME_OPERATIONS_ADDR"), os.Getenv("GAME_OPERATIONS_KEY"), os.Getenv("GAME_OPERATIONS_OPERATOR")
	if addr == "" && key == "" && operator == "" {
		return nil, nil
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil || !net.ParseIP(host).IsLoopback() || port == "" || port == "0" {
		return nil, errors.New("GAME_OPERATIONS_ADDR must be an explicit loopback listener")
	}
	handler, err := operations.NewHandler(service, key, operator)
	if err != nil {
		return nil, errors.New("private operations requires GAME_OPERATIONS_KEY of at least 32 bytes and GAME_OPERATIONS_OPERATOR")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := backend.DB.QueryContext(ctx, "SELECT server_id,batch_id,result_json FROM game_operation_batches LIMIT 0")
	if err != nil {
		return nil, fmt.Errorf("private operations schema (migration 0016): %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	reports, err := openPrivateReports(ctx, dsn)
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		_ = reports.Close()
		return nil, fmt.Errorf("bind private operations listener: %w", err)
	}
	collector := monitoring.New()
	routes := handler.Routes()
	routes.HandleFunc("POST /api/ops/v1/bi.summary", handler.Authorize(operations.BIRoute(reports)))
	routes.HandleFunc("POST /api/ops/v1/bi.world", handler.Authorize(operations.WorldBIRoute(reports)))
	routes.HandleFunc("GET /metrics", handler.Authorize(collector.Route(monitoring.Dependencies{
		GameDB: backend.DB,
		PingRedis: func(ctx context.Context) error {
			return backend.Sessions.Ping(ctx).Err()
		},
		PendingOutbox: func(ctx context.Context) (int64, error) {
			var pending int64
			err := reports.QueryRowContext(ctx, `SELECT COUNT(*) FROM game_chat_outbox WHERE published=FALSE`).Scan(&pending)
			return pending, err
		},
	})))
	server := &http.Server{Handler: routes, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 90 * time.Second, IdleTimeout: 60 * time.Second}
	return &privateOperations{server: server, listener: listener, reports: reports, metrics: collector}, nil
}

func openPrivateReports(ctx context.Context, dsn string) (*sql.DB, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, errors.New("invalid private reports database configuration")
	}
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(4 * time.Minute)
	rows, err := db.QueryContext(ctx, `SELECT origin_server_id,reviewed_at FROM game_chat_reviews USE INDEX (idx_chat_review_bi_day) LIMIT 0`)
	if err == nil {
		err = rows.Close()
	}
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("private BI indexes (migration 0017): %w", err)
	}
	rows, err = db.QueryContext(ctx, `SELECT completed_at FROM game_bi_ftue_steps WHERE FALSE UNION ALL SELECT occurred_at FROM game_bi_role_events WHERE FALSE`)
	if err == nil {
		err = rows.Close()
	}
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("private BI role facts (migration 0018): %w", err)
	}
	rows, err = db.QueryContext(ctx, `SELECT total_jade FROM game_bi_recharge_rank_changes WHERE FALSE`)
	if err == nil {
		err = rows.Close()
	}
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("private BI recharge ranks (migration 0019): %w", err)
	}
	rows, err = db.QueryContext(ctx, `SELECT event_id FROM game_bi_world_events WHERE FALSE UNION ALL SELECT CAST(id AS CHAR) FROM merge_batches USE INDEX (idx_merge_bi_time) WHERE FALSE`)
	if err == nil {
		err = rows.Close()
	}
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("private world BI events (migration 0020): %w", err)
	}
	return db, nil
}

func (o *privateOperations) observeJobs(jobs []game.Job) {
	for i, job := range jobs {
		if job.Run == nil {
			continue
		}
		jobs[i].Run = func(ctx context.Context, at time.Time) error {
			start := time.Now()
			err := job.Run(ctx, at)
			o.metrics.ObserveJob(job.Name, time.Since(start), err)
			return err
		}
	}
}

func (o *privateOperations) run(ctx context.Context) error {
	log.Printf("[gameserver] private operations listening on %s", o.listener.Addr())
	stopped := make(chan error, 1)
	go func() { stopped <- o.server.Serve(o.listener) }()
	select {
	case err := <-stopped:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := o.server.Shutdown(shutdownCtx)
		if err != nil {
			err = errors.Join(err, o.server.Close())
		}
		if serveErr := <-stopped; serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			err = errors.Join(err, serveErr)
		}
		return err
	}
}
