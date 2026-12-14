# go-ycsb

go-ycsb is a Go port of [YCSB](https://github.com/brianfrankcooper/YCSB). It fully supports all YCSB generators and the Core workload so we can do the basic CRUD benchmarks with Go.

## Why another Go YCSB?

+ We want to build a standard benchmark tool in Go.
+ We are not familiar with Java.

## Changes from upstream

This is a fork of [pingcap/go-ycsb](https://github.com/pingcap/go-ycsb) at commit `f030f99` (release v1.0.3), trimmed for benchmarking embedded databases. The workload definitions (`workloads/`), key generators (`pkg/generator`), core workload (`pkg/workload`) and latency measurement code (`pkg/measurement`) are unchanged.

- **Drivers.** Only `basic`, `mysql`, `rocksdb` and `sqlite` are kept; a new `cdb` driver was added (see [CDB](#cdb)). The aerospike, badger, boltdb, cassandra, dynamodb, elasticsearch, etcd, foundationdb, minio, mongodb, pegasus, pg, redis, s3, spanner and tikv drivers were removed, together with `fdb-dockerfile` and the helper files under `tool/` that only served them.
- **Toolchain.** The `go` directive is 1.27.5, and the dependencies were updated to current releases, including `mattn/go-sqlite3` v1.14.55 (was v2.0.1+incompatible), `go-sql-driver/mysql` v1.11.0, `magiconair/properties` v1.19.0, `spf13/cobra` v1.10.2 and `HdrHistogram/hdrhistogram-go` v1.4.0.
- **RocksDB.** The driver uses `linxGnu/grocksdb` v1.11.1 (RocksDB 11.1) instead of `tecbot/gorocksdb`, which no longer compiles against current RocksDB. All `rocksdb.*` property names and default values are unchanged and no option was removed. RocksDB 11 itself turns `arena_block_size=0` into min(1MB, write_buffer_size / 8) rather than write_buffer_size / 8.
- **Output.** `olekukonko/tablewriter` is v1.1.5, so `outputstyle=table` uses Unicode borders, left-aligned numbers and reformatted headers. The cell values are unchanged, and the default `plain` and the `json` styles are not affected.
- **Errors on close.** `go-ycsb` prints the error returned when it closes the database instead of discarding it.
- **Documentation fixes.** The `sqlite.journalmode` default is documented as `WAL`, which is what the driver has always used (upstream documented `DELETE`). `rocksdb.max_background_jobs` and `rocksdb.block_align` are marked as not read by the driver, and `rocksdb.wal_dir` is documented.
- **Code clean-ups for `go vet`.** These do not change behaviour: a keyed struct literal in `cmd/go-ycsb/main.go`, and a removed no-op loop initialiser in the RocksDB driver's `Scan`.

## Getting Started

### Download

https://github.com/pingcap/go-ycsb/releases/latest

**Linux**
```
wget -c https://github.com/pingcap/go-ycsb/releases/latest/download/go-ycsb-linux-amd64.tar.gz -O - | tar -xz

# give it a try
./go-ycsb --help
```

**OSX**
```
wget -c https://github.com/pingcap/go-ycsb/releases/latest/download/go-ycsb-darwin-amd64.tar.gz -O - | tar -xz

# give it a try
./go-ycsb --help
```

### Building from source

```bash
git clone https://github.com/pingcap/go-ycsb.git
cd go-ycsb
make

# give it a try
./bin/go-ycsb  --help
```

Notice:

+ The `go` directive in `go.mod` requires Go 1.27.5 or newer.
+ To use RocksDB, install the RocksDB development library and its link dependencies, for example on Fedora: `sudo dnf install rocksdb-devel gcc-c++ lz4-devel snappy-devel`. The driver uses [grocksdb](https://github.com/linxGnu/grocksdb) v1.11.1, which targets RocksDB 11.1.
+ `make` enables the `rocksdb` and `libsqlite3` build tags only if it can link a test program against `librocksdb` and `libsqlite3` with the C++ compiler; without `gcc-c++` it silently builds without both tags.

## Usage

Mostly, we can start from the official document [Running-a-Workload](https://github.com/brianfrankcooper/YCSB/wiki/Running-a-Workload).

### Shell

```basic
./bin/go-ycsb shell basic
» help
YCSB shell command

Usage:
  shell [command]

Available Commands:
  delete      Delete a record
  help        Help about any command
  insert      Insert a record
  read        Read a record
  scan        Scan starting at key
  table       Get or [set] the name of the table
  update      Update a record
```

### Load

```bash
./bin/go-ycsb load basic -P workloads/workloada
```

### Run

```bash
./bin/go-ycsb run basic -P workloads/workloada
```

## Supported Database

- MySQL / TiDB
- RocksDB
- Sqlite
- CDB (CDB64 files, via [cdbgo](https://github.com/SpaskeISO/cdbgo))

## Output configuration

|field|default value|description|
|-|-|-|
|measurementtype|"histogram"|The mechanism for recording measurements, one of `histogram`, `raw` or `csv`|
|measurement.output_file|""|File to write output to, default writes to stdout|

## Database Configuration

You can pass the database configurations through `-p field=value` in the command line directly.

Common configurations:

|field|default value|description|
|-|-|-|
|dropdata|false|Whether to remove all data before test|
|verbose|false|Output the execution query|
|debug.pprof|":6060"|Go debug profile address|

### MySQL & TiDB

|field|default value|description|
|-|-|-|
|mysql.host|"127.0.0.1"|MySQL Host|
|mysql.port|3306|MySQL Port|
|mysql.user|"root"|MySQL User|
|mysql.password||MySQL Password|
|mysql.db|"test"|MySQL Database|
|tidb.cluster_index|true|Whether to use cluster index, for TiDB only|
|tidb.instances|""|Comma-seperated address list of tidb instances (eg: `tidb-0:4000,tidb-1:4000`)|


### RocksDB

|field|default value|description|
|-|-|-|
|rocksdb.dir|"/tmp/rocksdb"|The directory to save data|
|rocksdb.allow_concurrent_memtable_writes|true|Sets whether to allow concurrent memtable writes|
|rocksdb.allow_mmap_reads|false|Enable/Disable mmap reads for reading sst tables|
|rocksdb.allow_mmap_writes|false|Enable/Disable mmap writes for writing sst tables|
|rocksdb.arena_block_size|0 (RocksDB 11 then uses min(1MB, write_buffer_size / 8))|Sets the size of one block in arena memory allocation|
|rocksdb.db_write_buffer_size|0(disable)|Sets the amount of data to build up in memtables across all column families before writing to disk|
|rocksdb.hard_pending_compaction_bytes_limit|256GB|Sets the bytes threshold at which all writes are stopped if estimated bytes needed to be compaction exceed this threshold|
|rocksdb.level0_file_num_compaction_trigger|4|Sets the number of files to trigger level-0 compaction|
|rocksdb.level0_slowdown_writes_trigger|20|Sets the soft limit on number of level-0 files|
|rocksdb.level0_stop_writes_trigger|36|Sets the maximum number of level-0 files. We stop writes at this point|
|rocksdb.max_bytes_for_level_base|256MB|Sets the maximum total data size for base level|
|rocksdb.max_bytes_for_level_multiplier|10|Sets the max Bytes for level multiplier|
|rocksdb.max_total_wal_size|0(\[sum of all write_buffer_size * max_write_buffer_number\] * 4)|Sets the maximum total wal size in bytes. Once write-ahead logs exceed this size, we will start forcing the flush of column families whose memtables are backed by the oldest live WAL file (i.e. the ones that are causing all the space amplification)|
|rocksdb.memtable_huge_page_size|0|Sets the page size for huge page for arena used by the memtable|
|rocksdb.num_levels|7|Sets the number of levels for this database|
|rocksdb.use_direct_reads|false|Enable/Disable direct I/O mode (O_DIRECT) for reads|
|rocksdb.use_fsync|false|Enable/Disable fsync|
|rocksdb.write_buffer_size|64MB|Sets the amount of data to build up in memory (backed by an unsorted log on disk) before converting to a sorted on-disk file|
|rocksdb.max_write_buffer_number|2|Sets the maximum number of write buffers that are built up in memory|
|rocksdb.max_background_jobs|2|**Not read by the driver** (documented upstream but never implemented; RocksDB's own default applies). Sets maximum number of concurrent background jobs (compactions and flushes)|
|rocksdb.block_size|4KB|Sets the approximate size of user data packed per block. Note that the block size specified here corresponds opts uncompressed data. The actual size of the unit read from disk may be smaller if compression is enabled|
|rocksdb.block_size_deviation|10|Sets the block size deviation. This is used opts close a block before it reaches the configured 'block_size'. If the percentage of free space in the current block is less than this specified number and adding a new record opts the block will exceed the configured block size, then this block will be closed and the new record will be written opts the next block|
|rocksdb.cache_index_and_filter_blocks|false|Indicating if we'd put index/filter blocks to the block cache. If not specified, each "table reader" object will pre-load index/filter block during table initialization|
|rocksdb.no_block_cache|false|Specify whether block cache should be used or not|
|rocksdb.pin_l0_filter_and_index_blocks_in_cache|false|Sets cache_index_and_filter_blocks. If is true and the below is true (hash_index_allow_collision), then filter and index blocks are stored in the cache, but a reference is held in the "table reader" object so the blocks are pinned and only evicted from cache when the table reader is freed|
|rocksdb.whole_key_filtering|true|Specify if whole keys in the filter (not just prefixes) should be placed. This must generally be true for gets opts be efficient|
|rocksdb.block_restart_interval|16|Sets the number of keys between restart points for delta encoding of keys. This parameter can be changed dynamically|
|rocksdb.filter_policy|nil|Sets the filter policy opts reduce disk reads. Many applications will benefit from passing the result of NewBloomFilterPolicy() here|
|rocksdb.index_type|kBinarySearch|Sets the index type used for this table. __kBinarySearch__: A space efficient index block that is optimized for binary-search-based index. __kHashSearch__: The hash index, if enabled, will do the hash lookup when `Options.prefix_extractor` is provided. __kTwoLevelIndexSearch__: A two-level index implementation. Both levels are binary search indexes|
|rocksdb.block_align|false|**Not read by the driver** (documented upstream but never implemented; RocksDB's own default applies). Enable/Disable align data blocks on lesser of page size and block size|
|rocksdb.wal_dir|""|Directory for the write-ahead log; empty means the same directory as the data|

### Sqlite

|field|default value|description|
|-|-|-|
|sqlite.db|"/tmp/sqlite.db"|Database path|
|sqlite.mode|"rwc"|Open Mode: ro, rc, rwc, memory|
|sqlite.journalmode|"WAL"|Journal mode: DELETE, TRUNCATE, PERSIST, MEMORY, WAL, OFF|
|sqlite.cache|"Shared"|Cache: shared, private|

### CDB

CDB64 files are written and read with [cdbgo](https://github.com/SpaskeISO/cdbgo) (`cdb64` package). A CDB file is immutable: `load` builds it and `run` only reads it. The driver picks its mode from `dotransactions`, which `load` sets to false and `run` sets to true.

|field|default value|description|
|-|-|-|
|cdb.path|"/tmp/ycsb.cdb"|Path of the CDB64 file. `load` writes it to `<cdb.path>.tmp` and renames it onto `cdb.path` when the load finishes|

- `load` (write mode) must run with one thread, because the CDB writer is not safe for concurrent use. With `threadcount` greater than 1 the driver refuses to start. Note that the go-ycsb default `threadcount` is 200, so pass `-p threadcount=1`.
- `load` will not overwrite an existing `cdb.path` unless `dropdata=true`, because a CDB file cannot be appended to.
- `run` (read mode) supports any number of threads. Only `Read` is supported: `Update`, `Insert`, `Delete` and `Scan` return a "not supported by CDB" error, so use read-only workloads such as `workloads/workloadc`. `dropdata=true` is refused in read mode.
- A read of a key that is not in the file returns an error.

```bash
./bin/go-ycsb load cdb -P workloads/workloadc -p cdb.path=/tmp/ycsb.cdb -p threadcount=1 -p dropdata=true
./bin/go-ycsb run cdb -P workloads/workloadc -p cdb.path=/tmp/ycsb.cdb -p threadcount=8
```

## TODO

- [ ] Support more measurement, like HdrHistogram
- [ ] Add tests for generators
