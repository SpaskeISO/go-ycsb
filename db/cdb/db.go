// Copyright 2026 Veljko Spasić
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// See the License for the specific language governing permissions and
// limitations under the License.

// Package cdb is a go-ycsb driver for CDB64 files written and read with
// github.com/SpaskeISO/cdbgo/cdb64.
//
// A CDB file is immutable: it is built once and then only read. The driver
// therefore has two modes, chosen by the dotransactions property, which
// go-ycsb sets to false for `load` and to true for `run`:
//
//   - write mode (load): every Insert is appended with Writer.Put, and Close
//     calls Writer.Finalize, which writes the hash tables and renames the
//     temporary file onto cdb.path. The writer is not safe for concurrent
//     use, so write mode requires threadcount=1.
//   - read mode (run): Read uses CDB.Get. Insert, Update, Delete and Scan
//     return ErrNotSupported.
package cdb

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/SpaskeISO/cdbgo/cdb64"
	"github.com/magiconair/properties"
	"github.com/pingcap/go-ycsb/pkg/prop"
	"github.com/pingcap/go-ycsb/pkg/util"
	"github.com/pingcap/go-ycsb/pkg/ycsb"
)

// properties
const (
	cdbPath        = "cdb.path"
	cdbPathDefault = "/tmp/ycsb.cdb"
)

// ErrNotSupported is returned for operations that an immutable CDB file
// cannot perform.
var ErrNotSupported = errors.New("not supported by CDB: CDB files are immutable")

type cdbCreator struct{}

type cdbDB struct {
	path string

	// Exactly one of writer and reader is set.
	writer *cdb64.Writer
	reader *cdb64.CDB

	r       *util.RowCodec
	bufPool *util.BufPool
}

func (c cdbCreator) Create(p *properties.Properties) (ycsb.DB, error) {
	path := p.GetString(cdbPath, cdbPathDefault)
	dropData := p.GetBool(prop.DropData, prop.DropDataDefault)

	db := &cdbDB{
		path:    path,
		r:       util.NewRowCodec(p),
		bufPool: util.NewBufPool(),
	}

	if p.GetBool(prop.DoTransactions, true) {
		// Read mode (run).
		if dropData {
			return nil, fmt.Errorf("cdb: dropdata=true is not allowed in read mode (run): it would delete %s before reading it", path)
		}
		reader, err := cdb64.Open(path)
		if err != nil {
			return nil, fmt.Errorf("cdb: open %s for reading: %w", path, err)
		}
		db.reader = reader
		return db, nil
	}

	// Write mode (load).
	if threads := p.GetInt64(prop.ThreadCount, prop.ThreadCountDefault); threads > 1 {
		return nil, fmt.Errorf("cdb: load must run with one thread, but threadcount is %d: the CDB writer is not safe for concurrent use; set -p threadcount=1 or --threads 1", threads)
	}

	if dropData {
		for _, f := range []string{path, path + ".tmp"} {
			if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
				return nil, fmt.Errorf("cdb: dropdata: remove %s: %w", f, err)
			}
		}
	} else if _, err := os.Stat(path); err == nil {
		return nil, fmt.Errorf("cdb: %s already exists and CDB files cannot be appended to; set dropdata=true to replace it", path)
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("cdb: stat %s: %w", path, err)
	}

	writer, err := cdb64.Create(path, "")
	if err != nil {
		return nil, fmt.Errorf("cdb: create %s: %w", path, err)
	}
	db.writer = writer
	return db, nil
}

func (db *cdbDB) Close() error {
	if db.writer != nil {
		if err := db.writer.Finalize(); err != nil {
			return fmt.Errorf("cdb: finalize %s: %w", db.path, err)
		}
		return nil
	}
	return db.reader.Close()
}

func (db *cdbDB) InitThread(ctx context.Context, _ int, _ int) context.Context {
	return ctx
}

func (db *cdbDB) CleanupThread(_ context.Context) {
}

func (db *cdbDB) getRowKey(table string, key string) []byte {
	return util.Slice(fmt.Sprintf("%s:%s", table, key))
}

func (db *cdbDB) Read(ctx context.Context, table string, key string, fields []string) (map[string][]byte, error) {
	if db.reader == nil {
		return nil, errors.New("cdb: Read is not supported in write mode (load)")
	}

	value, err := db.reader.Get(db.getRowKey(table, key))
	if err != nil {
		if errors.Is(err, cdb64.ErrNotFound) {
			return nil, fmt.Errorf("cdb: key %q not found in table %q: %w", key, table, err)
		}
		return nil, fmt.Errorf("cdb: read key %q: %w", key, err)
	}

	return db.r.Decode(value, fields)
}

func (db *cdbDB) Scan(ctx context.Context, table string, startKey string, count int, fields []string) ([]map[string][]byte, error) {
	return nil, fmt.Errorf("cdb: Scan is %w", ErrNotSupported)
}

func (db *cdbDB) Update(ctx context.Context, table string, key string, values map[string][]byte) error {
	return fmt.Errorf("cdb: Update is %w", ErrNotSupported)
}

func (db *cdbDB) Insert(ctx context.Context, table string, key string, values map[string][]byte) error {
	if db.writer == nil {
		return fmt.Errorf("cdb: Insert in read mode (run) is %w", ErrNotSupported)
	}

	rowKey := db.getRowKey(table, key)

	buf := db.bufPool.Get()
	defer db.bufPool.Put(buf)

	buf, err := db.r.Encode(buf, values)
	if err != nil {
		return err
	}
	return db.writer.Put(rowKey, buf)
}

func (db *cdbDB) Delete(ctx context.Context, table string, key string) error {
	return fmt.Errorf("cdb: Delete is %w", ErrNotSupported)
}

func init() {
	ycsb.RegisterDBCreator("cdb", cdbCreator{})
}
