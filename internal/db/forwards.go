package db

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"portpanel/internal/model"
)

const fwdCols = `id, name, protocol, listen_port, target_ip, target_port, enabled,
	backend, note, upload, download, traffic_reset_at, created_at, updated_at, kind`

type scanner interface{ Scan(...any) error }

func scanForward(s scanner) (model.Forward, error) {
	var f model.Forward
	var proto string
	var enabled int
	var resetAt, created, updated int64
	err := s.Scan(&f.ID, &f.Name, &proto, &f.ListenPort, &f.TargetIP, &f.TargetPort,
		&enabled, &f.Backend, &f.Note, &f.Upload, &f.Download, &resetAt, &created, &updated, &f.Kind)
	f.Protocol = model.Protocol(proto)
	f.Enabled = enabled != 0
	f.TrafficResetAt = unix(resetAt)
	f.CreatedAt = unix(created)
	f.UpdatedAt = unix(updated)
	return f, err
}

func unix(s int64) time.Time {
	if s == 0 {
		return time.Time{}
	}
	return time.Unix(s, 0).UTC()
}

func ts(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ListForwards returns all forwards ordered by id.
func (d *DB) ListForwards(ctx context.Context) ([]model.Forward, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT `+fwdCols+` FROM forwards ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Forward{}
	for rows.Next() {
		f, err := scanForward(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// GetForward returns one forward.
func (d *DB) GetForward(ctx context.Context, id int64) (model.Forward, error) {
	f, err := scanForward(d.sql.QueryRowContext(ctx, `SELECT `+fwdCols+` FROM forwards WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return f, ErrNotFound
	}
	return f, err
}

// CreateForward inserts f and sets its ID and timestamps.
func (d *DB) CreateForward(ctx context.Context, f *model.Forward) error {
	now := time.Now().UTC().Truncate(time.Second)
	if f.CreatedAt.IsZero() {
		f.CreatedAt = now
	}
	f.UpdatedAt = now
	res, err := d.sql.ExecContext(ctx, `INSERT INTO forwards
		(name, protocol, listen_port, target_ip, target_port, enabled, backend, note,
		 upload, download, traffic_reset_at, created_at, updated_at, kind)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		f.Name, string(f.Protocol), f.ListenPort, f.TargetIP, f.TargetPort, b2i(f.Enabled),
		f.Backend, f.Note, f.Upload, f.Download, ts(f.TrafficResetAt), ts(f.CreatedAt), ts(f.UpdatedAt), f.Kind)
	if err != nil {
		return err
	}
	f.ID, err = res.LastInsertId()
	return err
}

// UpdateForward saves the editable fields of f (not traffic counters).
func (d *DB) UpdateForward(ctx context.Context, f *model.Forward) error {
	f.UpdatedAt = time.Now().UTC().Truncate(time.Second)
	res, err := d.sql.ExecContext(ctx, `UPDATE forwards SET name = ?, protocol = ?,
		listen_port = ?, target_ip = ?, target_port = ?, enabled = ?, backend = ?, note = ?,
		updated_at = ?, kind = ? WHERE id = ?`,
		f.Name, string(f.Protocol), f.ListenPort, f.TargetIP, f.TargetPort, b2i(f.Enabled),
		f.Backend, f.Note, ts(f.UpdatedAt), f.Kind, f.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteForward removes a forward.
func (d *DB) DeleteForward(ctx context.Context, id int64) error {
	res, err := d.sql.ExecContext(ctx, `DELETE FROM forwards WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// AddTraffic adds byte deltas to many forwards in one transaction.
func (d *DB) AddTraffic(ctx context.Context, deltas map[int64]model.Traffic) error {
	if len(deltas) == 0 {
		return nil
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `UPDATE forwards SET upload = upload + ?, download = download + ? WHERE id = ?`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for id, t := range deltas {
		if t.Up == 0 && t.Down == 0 {
			continue
		}
		if _, err := stmt.ExecContext(ctx, int64(t.Up), int64(t.Down), id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ResetTraffic zeroes counters of one forward, or all when id == 0.
func (d *DB) ResetTraffic(ctx context.Context, id int64) error {
	now := time.Now().Unix()
	if id == 0 {
		_, err := d.sql.ExecContext(ctx, `UPDATE forwards SET upload = 0, download = 0, traffic_reset_at = ?`, now)
		return err
	}
	res, err := d.sql.ExecContext(ctx, `UPDATE forwards SET upload = 0, download = 0, traffic_reset_at = ? WHERE id = ?`, now, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ReplaceForwards deletes all forwards and inserts the given ones (restore).
func (d *DB) ReplaceForwards(ctx context.Context, fwds []model.Forward, replace bool) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if replace {
		if _, err := tx.ExecContext(ctx, `DELETE FROM forwards`); err != nil {
			return err
		}
	}
	now := time.Now().Unix()
	for _, f := range fwds {
		created := ts(f.CreatedAt)
		if created == 0 {
			created = now
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO forwards
			(name, protocol, listen_port, target_ip, target_port, enabled, backend, note,
			 upload, download, traffic_reset_at, created_at, updated_at, kind)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			f.Name, string(f.Protocol), f.ListenPort, f.TargetIP, f.TargetPort, b2i(f.Enabled),
			f.Backend, f.Note, f.Upload, f.Download, ts(f.TrafficResetAt), created, now, f.Kind); err != nil {
			return err
		}
	}
	return tx.Commit()
}
