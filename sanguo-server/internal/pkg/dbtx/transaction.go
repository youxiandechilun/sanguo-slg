package dbtx

import (
	"context"
	"database/sql"
	"errors"
)

type Executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
	PrepareContext(context.Context, string) (*sql.Stmt, error)
}

type transaction struct {
	db    *sql.DB
	tx    *sql.Tx
	after []func()
}

type transactionKey struct{}

// Within joins a caller transaction on the same database. Calls inside fn must
// propagate errors so the outer transaction can roll back all participating domains.
func Within(ctx context.Context, db *sql.DB, fn func(context.Context) error) (err error) {
	if current, ok := ctx.Value(transactionKey{}).(*transaction); ok {
		if current.db != db {
			return errors.New("cannot join a transaction on a different database")
		}
		return fn(ctx)
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer func() {
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, rollbackErr)
		}
	}()
	current := &transaction{db: db, tx: tx}
	if err = fn(context.WithValue(ctx, transactionKey{}, current)); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	for _, done := range current.after {
		done()
	}
	return nil
}

func Queryer(ctx context.Context, db *sql.DB) Executor {
	if current, ok := ctx.Value(transactionKey{}).(*transaction); ok && current.db == db {
		return current.tx
	}
	return db
}

// AfterCommit installs a non-blocking notification owned by the active transaction.
// With no transaction the caller has no pending transaction boundary and is notified immediately.
func AfterCommit(ctx context.Context, notify func()) {
	if current, ok := ctx.Value(transactionKey{}).(*transaction); ok {
		current.after = append(current.after, notify)
		return
	}
	notify()
}
