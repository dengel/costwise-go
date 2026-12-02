package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	_ "github.com/mattn/go-sqlite3"
	"time"
)

func openStore(ctx context.Context, path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.ExecContext(ctx, `PRAGMA busy_timeout=5000; CREATE TABLE IF NOT EXISTS experiments(id INTEGER PRIMARY KEY, spec TEXT NOT NULL); CREATE TABLE IF NOT EXISTS runs(id INTEGER PRIMARY KEY, snapshot TEXT NOT NULL); CREATE TABLE IF NOT EXISTS demo_seed(version INTEGER PRIMARY KEY);`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

type writer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func save(ctx context.Context, tx writer, r Run) (int64, error) {
	r.Created = time.Now().UTC().Format(time.RFC3339Nano)
	b, err := json.Marshal(r)
	if err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO runs(snapshot) VALUES (?)", string(b))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// evaluateRuns accepts either the database (durable per-task writes) or the
// startup transaction (both demonstration runs appear together).
func (e engine) evaluateRuns(ctx context.Context, db writer, d Dataset, delay time.Duration, policies ...string) ([]int64, error) {
	for _, p := range policies {
		if !validPolicy(p) {
			return nil, fmt.Errorf("unknown policy %q", p)
		}
	}
	var ids []int64
	for _, policy := range policies {
		r := e.newRun(d, policy)
		id, err := e.executeRun(ctx, db, d, delay, r)
		if err != nil {
			return ids, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}
func (e engine) executeRun(ctx context.Context, db writer, d Dataset, delay time.Duration, r Run) (int64, error) {
	id, err := save(ctx, db, r)
	if err != nil {
		return id, err
	}

	for _, t := range d.Tasks {
		if delay > 0 {
			select {
			case <-ctx.Done():
				return id, ctx.Err()
			case <-time.After(delay):
			}
		}
		if err := ctx.Err(); err != nil {
			return id, err
		}
		result, err := json.Marshal(e.scoreTask(ctx, r, t))
		if err != nil {
			return id, err
		}
		// Finish recording a returned attempt even if the caller just canceled.
		checkpoint, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		_, err = db.ExecContext(checkpoint, "UPDATE runs SET snapshot=json_insert(snapshot,'$.Results[#]',json(?)) WHERE id=?", string(result), id)
		cancel()
		if err != nil {
			return id, err
		}
	}
	_, err = db.ExecContext(ctx, "UPDATE runs SET snapshot=json_set(snapshot,'$.Status','completed') WHERE id=?", id)
	if err != nil {
		return id, err
	}
	return id, nil
}
func seedDemo(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO demo_seed VALUES(1)")
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		e, err := loadEngine("")
		if err != nil {
			return err
		}
		d, err := loadDataset("sample-v1", e.config.Provider)
		if err != nil {
			return err
		}
		if _, err = e.evaluateRuns(ctx, tx, d, 0, "fixed-v1", "category-v1"); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func readRuns(ctx context.Context, db *sql.DB) ([]Run, error) {
	rows, e := db.QueryContext(ctx, "SELECT id,snapshot FROM runs ORDER BY id DESC")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var runs []Run
	for rows.Next() {
		var id int64
		var s string
		if e := rows.Scan(&id, &s); e != nil {
			return nil, e
		}
		var r Run
		if e := json.Unmarshal([]byte(s), &r); e != nil {
			return nil, fmt.Errorf("run %d: %w", id, e)
		}
		if r.Status == "" {
			r.Status = "completed"
			r.Planned = len(r.Results)
		}
		r.ID = id
		runs = append(runs, r)
	}
	return runs, rows.Err()
}
