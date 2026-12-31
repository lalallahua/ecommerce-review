package data

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"

	"github.com/go-mysql-org/go-mysql/mysql"
	"github.com/go-mysql-org/go-mysql/replication"
	driver "github.com/go-sql-driver/mysql"
	"github.com/segmentio/kafka-go"
)

type publisher interface {
	WriteMessages(context.Context, ...kafka.Message) error
}

type checkpoint struct {
	mysql.Position
	Snapshot bool `json:",omitempty"`
}

type reviewStream struct {
	schema     string
	columns    []string
	checkpoint string
	writer     publisher
	pending    []kafka.Message
}

// StreamReviews 先记录位点再扫描存量，扫描期间提交的变更由 binlog 按顺序重放。
func StreamReviews(ctx context.Context, dsn string, serverID uint32, writer *kafka.Writer) error {
	if dsn == "" {
		return errors.New("set MYSQL_CDC_DSN in .env")
	}
	cfg, err := driver.ParseDSN(dsn)
	if err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		return err
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		return err
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	var uuid, format, image string
	if err := db.QueryRowContext(ctx, "SELECT @@server_uuid, @@binlog_format, @@binlog_row_image").Scan(&uuid, &format, &image); err != nil {
		return err
	}
	if format != "ROW" || image != "FULL" {
		return errors.New("review-cdc requires ROW binlog with FULL row images")
	}
	if err := os.MkdirAll(".local", 0755); err != nil {
		return err
	}
	s := reviewStream{
		schema: cfg.DBName, writer: writer,
		checkpoint: fmt.Sprintf(".local/review-cdc-%s-%s-%s.json", uuid, cfg.DBName, writer.Topic),
	}
	pos, err := s.startPosition(ctx, db)
	if err != nil {
		return err
	}
	syncer := replication.NewBinlogSyncer(replication.BinlogSyncerConfig{
		ServerID: serverID, Host: host, Port: uint16(n), User: cfg.User, Password: cfg.Passwd,
		TLSConfig: cfg.TLS, DisableRetrySync: true,
	})
	defer syncer.Close()
	stream, err := syncer.StartSync(pos.Position)
	if err != nil {
		return err
	}
	for {
		event, err := stream.GetEvent(ctx)
		if err != nil {
			return err
		}
		if err := s.consume(ctx, &pos, event); err != nil {
			return err
		}
	}
}

func (s *reviewStream) startPosition(ctx context.Context, db *sql.DB) (checkpoint, error) {
	var pos checkpoint
	b, err := os.ReadFile(s.checkpoint)
	switch {
	case errors.Is(err, os.ErrNotExist):
		var ignore any
		if err := db.QueryRowContext(ctx, "SHOW BINARY LOG STATUS").Scan(&pos.Name, &pos.Pos, &ignore, &ignore, &ignore); err != nil {
			return pos, err
		}
		// 快照中断后仍从原始位点重放，避免漏掉已发布行的删除事件。
		pos.Snapshot = true
		err = s.save(pos)
	case err == nil:
		err = json.Unmarshal(b, &pos)
	}
	if err != nil {
		return pos, err
	}
	query := "SELECT * FROM review_info"
	if !pos.Snapshot {
		query += " LIMIT 0"
	}
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return pos, err
	}
	defer rows.Close()
	s.columns, err = rows.Columns()
	if err != nil || !pos.Snapshot {
		return pos, err
	}
	if err := s.snapshot(ctx, rows); err != nil {
		return pos, err
	}
	pos.Snapshot = false
	return pos, s.save(pos)
}

func (s *reviewStream) snapshot(ctx context.Context, rows *sql.Rows) error {
	values := make([]any, len(s.columns))
	dest := make([]any, len(values))
	for i := range dest {
		dest[i] = &values[i]
	}
	count := 0
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		s.enqueue("INSERT", values)
		count++
		if len(s.pending) == 100 {
			if err := s.flush(ctx); err != nil {
				return err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := s.flush(ctx); err != nil {
		return err
	}
	slog.Info("review snapshot published", "rows", count)
	return nil
}

func (s *reviewStream) consume(ctx context.Context, pos *checkpoint, event *replication.BinlogEvent) error {
	switch e := event.Event.(type) {
	case *replication.RotateEvent:
		pos.Name = string(e.NextLogName)
		pos.Pos = uint32(e.Position)
		return s.save(*pos)
	case *replication.TransactionPayloadEvent:
		for _, inner := range e.Events {
			if err := s.consume(ctx, pos, inner); err != nil {
				return err
			}
		}
	case *replication.RowsEvent:
		if string(e.Table.Schema) != s.schema || string(e.Table.Table) != "review_info" {
			return nil
		}
		if int(e.ColumnCount) != len(s.columns) {
			return errors.New("review_info columns changed, rebuild the index and checkpoint")
		}
		switch e.Type() {
		case replication.EnumRowsEventTypeInsert:
			for _, row := range e.Rows {
				s.enqueue("INSERT", row)
			}
		case replication.EnumRowsEventTypeUpdate:
			// FULL 模式下 UPDATE 交替携带修改前、修改后的行。
			for i := 1; i < len(e.Rows); i += 2 {
				s.enqueue("UPDATE", e.Rows[i])
			}
		case replication.EnumRowsEventTypeDelete:
			for _, row := range e.Rows {
				s.enqueue("DELETE", row)
			}
		}
	case *replication.XIDEvent:
		if len(s.pending) == 0 {
			return nil
		}
		if err := s.flush(ctx); err != nil {
			return err
		}
		pos.Pos = event.Header.LogPos
		return s.save(*pos)
	}
	return nil
}

func (s *reviewStream) flush(ctx context.Context) error {
	if len(s.pending) == 0 {
		return nil
	}
	if err := s.writer.WriteMessages(ctx, s.pending...); err != nil {
		return err
	}
	s.pending = nil
	return nil
}

func (s *reviewStream) save(pos checkpoint) error {
	b, err := json.Marshal(pos)
	if err != nil {
		return err
	}
	tmp := s.checkpoint + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, s.checkpoint)
}
