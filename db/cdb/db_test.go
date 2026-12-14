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

package cdb

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/SpaskeISO/cdbgo/cdb64"
	"github.com/magiconair/properties"
	"github.com/pingcap/go-ycsb/pkg/prop"
	"github.com/pingcap/go-ycsb/pkg/ycsb"
)

const (
	testTable      = "usertable"
	testRecords    = 500
	testFieldCount = 4
)

func newProps(path string, doTransactions bool, kv ...string) *properties.Properties {
	p := properties.NewProperties()
	p.Set(cdbPath, path)
	p.Set(prop.DoTransactions, fmt.Sprintf("%t", doTransactions))
	p.Set(prop.ThreadCount, "1")
	p.Set(prop.FieldCount, fmt.Sprintf("%d", testFieldCount))
	for i := 0; i+1 < len(kv); i += 2 {
		p.Set(kv[i], kv[i+1])
	}
	return p
}

func testKey(i int) string {
	return fmt.Sprintf("user%d", i)
}

func testValues(i int) map[string][]byte {
	values := make(map[string][]byte, testFieldCount)
	for f := 0; f < testFieldCount; f++ {
		values[fmt.Sprintf("field%d", f)] = []byte(fmt.Sprintf("value-%d-%d", i, f))
	}
	return values
}

func mustCreate(t *testing.T, p *properties.Properties) ycsb.DB {
	t.Helper()
	db, err := cdbCreator{}.Create(p)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return db
}

// load writes testRecords records to path and finalizes the file.
func load(t *testing.T, path string, kv ...string) {
	t.Helper()
	ctx := context.Background()
	db := mustCreate(t, newProps(path, false, kv...))
	for i := 0; i < testRecords; i++ {
		if err := db.Insert(ctx, testTable, testKey(i), testValues(i)); err != nil {
			t.Fatalf("Insert %d: %v", i, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close (Finalize): %v", err)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temporary file still present after Finalize: %v", err)
	}
}

func TestLoadThenReadEveryKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.cdb")
	load(t, path)

	ctx := context.Background()
	db := mustCreate(t, newProps(path, true))
	defer db.Close()

	for i := 0; i < testRecords; i++ {
		got, err := db.Read(ctx, testTable, testKey(i), nil)
		if err != nil {
			t.Fatalf("Read %s: %v", testKey(i), err)
		}
		want := testValues(i)
		if len(got) != len(want) {
			t.Fatalf("Read %s: got %d fields, want %d", testKey(i), len(got), len(want))
		}
		for f, v := range want {
			if !bytes.Equal(got[f], v) {
				t.Fatalf("Read %s field %s: got %q, want %q", testKey(i), f, got[f], v)
			}
		}
	}

	// Reading a subset of fields returns only those fields.
	got, err := db.Read(ctx, testTable, testKey(7), []string{"field1"})
	if err != nil {
		t.Fatalf("Read with fields: %v", err)
	}
	if len(got) != 1 || !bytes.Equal(got["field1"], testValues(7)["field1"]) {
		t.Fatalf("Read with fields: got %q", got)
	}
}

// TestConcurrentReads checks that one reader can serve several go-ycsb
// threads at once (run with -race).
func TestConcurrentReads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.cdb")
	load(t, path)

	db := mustCreate(t, newProps(path, true, prop.ThreadCount, "8"))
	defer db.Close()

	const threads = 8
	errc := make(chan error, threads)
	for th := 0; th < threads; th++ {
		go func(th int) {
			ctx := context.Background()
			for i := th; i < testRecords; i += threads {
				got, err := db.Read(ctx, testTable, testKey(i), nil)
				if err != nil {
					errc <- fmt.Errorf("Read %s: %w", testKey(i), err)
					return
				}
				if !bytes.Equal(got["field0"], testValues(i)["field0"]) {
					errc <- fmt.Errorf("Read %s: got %q", testKey(i), got["field0"])
					return
				}
			}
			errc <- nil
		}(th)
	}
	for th := 0; th < threads; th++ {
		if err := <-errc; err != nil {
			t.Error(err)
		}
	}
}

func TestReadMissingKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.cdb")
	load(t, path)

	db := mustCreate(t, newProps(path, true))
	defer db.Close()

	_, err := db.Read(context.Background(), testTable, testKey(testRecords), nil)
	if !errors.Is(err, cdb64.ErrNotFound) {
		t.Fatalf("Read of missing key: got error %v, want cdb64.ErrNotFound", err)
	}
}

func TestUnsupportedOperations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.cdb")
	load(t, path)

	ctx := context.Background()
	db := mustCreate(t, newProps(path, true))
	defer db.Close()

	_, scanErr := db.Scan(ctx, testTable, testKey(0), 10, nil)
	errs := map[string]error{
		"Update": db.Update(ctx, testTable, testKey(0), testValues(1)),
		"Delete": db.Delete(ctx, testTable, testKey(0)),
		"Scan":   scanErr,
		"Insert": db.Insert(ctx, testTable, testKey(testRecords), testValues(testRecords)),
	}
	for op, err := range errs {
		if !errors.Is(err, ErrNotSupported) {
			t.Errorf("%s in read mode: got error %v, want ErrNotSupported", op, err)
		}
	}

	// The file is unchanged: key 0 still has its original value.
	got, err := db.Read(ctx, testTable, testKey(0), nil)
	if err != nil {
		t.Fatalf("Read after unsupported operations: %v", err)
	}
	if !bytes.Equal(got["field0"], testValues(0)["field0"]) {
		t.Fatalf("key 0 changed: got %q", got["field0"])
	}
}

func TestWriteModeRejectsMultipleThreads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.cdb")
	_, err := cdbCreator{}.Create(newProps(path, false, prop.ThreadCount, "4"))
	if err == nil {
		t.Fatal("Create in write mode with threadcount=4: got nil error")
	}
	if _, statErr := os.Stat(path + ".tmp"); !os.IsNotExist(statErr) {
		t.Fatalf("temporary file created despite error: %v", statErr)
	}

	// Read mode may use several threads.
	load(t, path)
	db := mustCreate(t, newProps(path, true, prop.ThreadCount, "4"))
	db.Close()
}

func TestWriteModeReadIsRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.cdb")
	db := mustCreate(t, newProps(path, false))
	defer db.Close()
	if _, err := db.Read(context.Background(), testTable, testKey(0), nil); err == nil {
		t.Fatal("Read in write mode: got nil error")
	}
}

func TestDropData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.cdb")
	load(t, path)

	// Without dropdata an existing file is not replaced.
	if _, err := (cdbCreator{}).Create(newProps(path, false)); err == nil {
		t.Fatal("Create in write mode over an existing file without dropdata: got nil error")
	}

	// With dropdata the file is replaced.
	ctx := context.Background()
	db := mustCreate(t, newProps(path, false, prop.DropData, "true"))
	if err := db.Insert(ctx, testTable, "only", testValues(0)); err != nil {
		t.Fatalf("Insert: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	r := mustCreate(t, newProps(path, true))
	defer r.Close()
	if _, err := r.Read(ctx, testTable, "only", nil); err != nil {
		t.Fatalf("Read new key: %v", err)
	}
	if _, err := r.Read(ctx, testTable, testKey(0), nil); !errors.Is(err, cdb64.ErrNotFound) {
		t.Fatalf("Read old key after dropdata: got %v, want cdb64.ErrNotFound", err)
	}

	// dropdata in read mode is refused rather than deleting the file.
	if _, err := (cdbCreator{}).Create(newProps(path, true, prop.DropData, "true")); err == nil {
		t.Fatal("Create in read mode with dropdata=true: got nil error")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("file missing after refused read-mode dropdata: %v", err)
	}
}
