package store

import (
	"database/sql"
	_ "embed"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

//go:embed schema/0001_init.sql
var initSQL string

//go:embed schema/0002_tasks.sql
var tasksSQL string

//go:embed schema/0003_task_deps.sql
var taskDepsSQL string

//go:embed schema/0004_task_skills.sql
var taskSkillsSQL string

//go:embed schema/0005_task_bids.sql
var taskBidsSQL string

//go:embed schema/0006_task_artifacts.sql
var taskArtifactsSQL string

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create data dir: %w", err)
		}
	}
	dsn := "file:" + path +
		"?_pragma=busy_timeout(5000)" +
		"&_pragma=journal_mode(WAL)" +
		"&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	if _, err := db.Exec(initSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	if _, err := db.Exec(tasksSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate tasks: %w", err)
	}
	if _, err := db.Exec(taskDepsSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate task dependencies: %w", err)
	}
	if _, err := db.Exec(taskSkillsSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate task skills: %w", err)
	}
	if _, err := db.Exec(taskBidsSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate task bids: %w", err)
	}
	if _, err := db.Exec(taskArtifactsSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate task artifacts: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func encodeEmbedding(v []float32) []byte {
	if len(v) == 0 {
		return nil
	}
	buf := make([]byte, 4*len(v))
	for i, f := range v {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(f))
	}
	return buf
}

func decodeEmbedding(b []byte) []float32 {
	if len(b) == 0 || len(b)%4 != 0 {
		return nil
	}
	out := make([]float32, len(b)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
	}
	return out
}
