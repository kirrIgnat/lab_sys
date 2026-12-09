package file

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type FileRepository interface {
	Create(context.Context, File) error
	Activate(context.Context, string) error
	GetByID(context.Context, string) (*File, error)
	List(context.Context) ([]File, error)
	BeginDelete(context.Context, string) (*File, error)
	ClaimCleanup(context.Context, time.Time) ([]File, error)
	Delete(context.Context, string) error
}


type PostgresRepository struct{ DB *sql.DB }

func (p *PostgresRepository) Create(ctx context.Context, f File) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, e := p.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	_, e = tx.ExecContext(ctx, `INSERT INTO files(id,original_name,size,content_type,created_at,state) VALUES($1,$2,$3,$4,$5,'pending')`, f.ID, f.Name, f.Size, f.ContentType, f.CreatedAt)
	if e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO file_locations(file_id,node_id) VALUES($1,$2)`, f.ID, f.StorageNode)
	if e != nil {
		return e
	}
	return tx.Commit()
}


func (p *PostgresRepository) Activate(ctx context.Context, id string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, e := p.DB.ExecContext(ctx, `UPDATE files SET state='ready' WHERE id=$1 AND state='pending'`, id)
	if e != nil {
		return e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return e
	}
	if n == 0 {
		return ErrUnavailable
	}
	return nil
}

const columns = `SELECT f.id,f.original_name,f.size,f.content_type,f.created_at,l.node_id FROM files f JOIN file_locations l ON l.file_id=f.id`

type scanner interface{ Scan(...any) error }

func scan(s scanner) (*File, error) {
	f := &File{}
	e := s.Scan(&f.ID, &f.Name, &f.Size, &f.ContentType, &f.CreatedAt, &f.StorageNode)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return f, e
}
func (p *PostgresRepository) GetByID(ctx context.Context, id string) (*File, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return scan(p.DB.QueryRowContext(ctx, columns+` WHERE f.id=$1 AND f.state='ready'`, id))
}
func readRows(rows *sql.Rows) ([]File, error) {
	defer rows.Close()
	out := []File{}
	for rows.Next() {
		f, e := scan(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, *f)
	}
	return out, rows.Err()
}


func (p *PostgresRepository) List(ctx context.Context) ([]File, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	rows, e := p.DB.QueryContext(ctx, columns+` WHERE f.state='ready' ORDER BY f.created_at,f.id`)
	if e != nil {
		return nil, e
	}
	return readRows(rows)
}


func (p *PostgresRepository) BeginDelete(ctx context.Context, id string) (*File, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return scan(p.DB.QueryRowContext(ctx, `WITH changed AS (UPDATE files SET state='deleting' WHERE id=$1 AND state IN ('ready','deleting') RETURNING *) SELECT f.id,f.original_name,f.size,f.content_type,f.created_at,l.node_id FROM changed f JOIN file_locations l ON l.file_id=f.id`, id))
}


func (p *PostgresRepository) ClaimCleanup(ctx context.Context, cutoff time.Time) ([]File, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, e := p.DB.ExecContext(ctx, `UPDATE files SET state='deleting' WHERE state='pending' AND created_at<$1`, cutoff)
	if e != nil {
		return nil, e
	}
	rows, e := p.DB.QueryContext(ctx, columns+` WHERE f.state='deleting' ORDER BY f.created_at LIMIT 100`)
	if e != nil {
		return nil, e
	}
	return readRows(rows)
}


func (p *PostgresRepository) Delete(ctx context.Context, id string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, e := p.DB.ExecContext(ctx, `DELETE FROM files WHERE id=$1 AND state='deleting'`, id)
	return e
}
