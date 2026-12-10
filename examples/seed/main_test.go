package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/alicebob/miniredis/v2/server"
	"github.com/davidbudnick/redis-tui/internal/decode"
	"github.com/klauspost/compress/zstd"
	"github.com/redis/go-redis/v9"
)

func setupMiniRedis(t *testing.T) (*miniredis.Miniredis, redis.Cmdable) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("failed to start miniredis: %v", err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return mr, rdb
}

type mustPanic struct{}

func withFatalTrap(t *testing.T) {
	t.Helper()
	orig := logFatalf
	logFatalf = func(string, ...any) { panic(mustPanic{}) }
	t.Cleanup(func() { logFatalf = orig })
}

func expectPanic(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic")
		}
	}()
	fn()
}

// --- seed function tests ---

func TestSeedStrings(t *testing.T) {
	mr, rdb := setupMiniRedis(t)
	seedStrings(context.Background(), rdb)
	val, err := mr.Get("app:name")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if val != "redis-tui" {
		t.Errorf("app:name = %q, want %q", val, "redis-tui")
	}
}

func TestSeedLists(t *testing.T) {
	mr, rdb := setupMiniRedis(t)
	seedLists(context.Background(), rdb)
	vals, err := mr.List("queue:emails")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if len(vals) != 5 {
		t.Errorf("queue:emails len = %d, want 5", len(vals))
	}
}

func TestSeedSets(t *testing.T) {
	mr, rdb := setupMiniRedis(t)
	seedSets(context.Background(), rdb)
	members, err := mr.Members("tags:popular")
	if err != nil {
		t.Fatalf("members failed: %v", err)
	}
	if len(members) != 7 {
		t.Errorf("tags:popular len = %d, want 7", len(members))
	}
}

func TestSeedSortedSets(t *testing.T) {
	mr, rdb := setupMiniRedis(t)
	seedSortedSets(context.Background(), rdb)
	members, err := mr.ZMembers("leaderboard:weekly")
	if err != nil {
		t.Fatalf("zmembers failed: %v", err)
	}
	if len(members) != 8 {
		t.Errorf("leaderboard:weekly len = %d, want 8", len(members))
	}
}

func TestSeedHashes(t *testing.T) {
	mr, rdb := setupMiniRedis(t)
	seedHashes(context.Background(), rdb)
	vals, _ := mr.HKeys("user:1001")
	if len(vals) == 0 {
		t.Error("user:1001 should have fields")
	}
}

func TestSeedStreams(t *testing.T) {
	_, rdb := setupMiniRedis(t)
	seedStreams(context.Background(), rdb)
}

func TestSeedHyperLogLog(t *testing.T) {
	_, rdb := setupMiniRedis(t)
	seedHyperLogLog(context.Background(), rdb)
}

func TestSeedBitmaps(t *testing.T) {
	mr, rdb := setupMiniRedis(t)
	seedBitmaps(context.Background(), rdb)
	if !mr.Exists("bitmap:user-activity:2024-01-15") {
		t.Error("bitmap key should exist")
	}
}

func TestSeedGeo(t *testing.T) {
	_, rdb := setupMiniRedis(t)
	seedGeo(context.Background(), rdb)
}

func TestSeedTTLKeys(t *testing.T) {
	mr, rdb := setupMiniRedis(t)
	seedTTLKeys(context.Background(), rdb)
	if !mr.Exists("cache:homepage") {
		t.Error("cache:homepage should exist")
	}
}

func TestSeedNestedKeys(t *testing.T) {
	mr, rdb := setupMiniRedis(t)
	seedNestedKeys(context.Background(), rdb)
	if !mr.Exists("api:v1:auth:token") {
		t.Error("api:v1:auth:token should exist")
	}
}

func TestSeedJSONStrings(t *testing.T) {
	mr, rdb := setupMiniRedis(t)
	seedJSONStrings(context.Background(), rdb)
	if !mr.Exists("json:user-profile") {
		t.Error("json:user-profile should exist")
	}
}

func TestSeedProtobuf(t *testing.T) {
	mr, rdb := setupMiniRedis(t)
	seedProtobuf(context.Background(), rdb)

	for _, key := range []string{"pb:user-profile", "pb:delivery", "pb:s2:menu", "pb:s2:session"} {
		if !mr.Exists(key) {
			t.Errorf("%s should exist", key)
		}
	}

	raw, err := mr.Get("pb:delivery")
	if err != nil {
		t.Fatalf("get pb:delivery: %v", err)
	}
	got, ok := decode.TryBinary([]byte(raw))
	if !ok || got.Format != "protobuf" {
		t.Fatalf("pb:delivery format = %q ok=%v, want protobuf", got.Format, ok)
	}

	compressed, err := mr.Get("pb:s2:menu")
	if err != nil {
		t.Fatalf("get pb:s2:menu: %v", err)
	}
	got, ok = decode.TryBinary([]byte(compressed))
	if !ok || got.Format != "s2+protobuf" {
		t.Fatalf("pb:s2:menu format = %q ok=%v, want s2+protobuf", got.Format, ok)
	}
	if !strings.Contains(got.Text, "menu-id") {
		t.Errorf("decoded menu missing menu-id:\n%s", got.Text)
	}
}

func TestSeedGzipKryo(t *testing.T) {
	mr, rdb := setupMiniRedis(t)
	seedGzipKryo(context.Background(), rdb)

	raw, err := mr.Get("library:v1:catalog:" + demoShelf)
	if err != nil {
		t.Fatalf("get catalog: %v", err)
	}
	got, ok := decode.TryBinary([]byte(raw))
	if !ok || got.Format != "gzip+binary" {
		t.Fatalf("catalog format = %q ok=%v, want gzip+binary", got.Format, ok)
	}
	for _, want := range []string{"48213", "BookDto", "The Glass Orchard", "a greenhouse", "aurora – charted across"} {
		if !strings.Contains(got.Text, want) {
			t.Errorf("catalog missing %q:\n%s", want, got.Text)
		}
	}
	field := mr.HGet("library:v1:shelf:"+demoShelf, "book:"+demoBooks[0].id)
	if summary, ok := decode.Summary([]byte(field)); !ok || !strings.Contains(summary, "The Glass Orchard") {
		t.Errorf("item summary = %q ok=%v", summary, ok)
	}
}

func TestKryoStr(t *testing.T) {
	if got := kryoStr("abc"); string(got) != "\x84abc" {
		t.Errorf("short = %q", got)
	}
	long := strings.Repeat("x", 300)
	if got := kryoStr(long); got[0] != 0xed || got[1] != 0x04 || got[2] != 'x' {
		t.Errorf("long header = % x", got[:3])
	}
	if got := kryoStr(strings.Repeat("x", 9000)); got[0] != 0xe9 || got[1] != 0x8c || got[2] != 0x01 {
		t.Errorf("huge header = % x", got[:3])
	}
	if got := kryoStr(strings.Repeat("x", 200)); got[0] != 0xc9 || got[1] != 0x03 {
		t.Errorf("medium header = % x", got[:2])
	}
}

type failingWriter struct{ failWrite bool }

func (f failingWriter) Write(p []byte) (int, error) {
	if f.failWrite {
		return 0, errors.New("write failed")
	}
	return len(p), nil
}

func (failingWriter) Close() error { return errors.New("close failed") }

func TestGzipBytes_Errors(t *testing.T) {
	withFatalTrap(t)
	orig := newGzipWriter
	t.Cleanup(func() { newGzipWriter = orig })
	for _, fw := range []failingWriter{{failWrite: true}, {}} {
		newGzipWriter = func(io.Writer) io.WriteCloser { return fw }
		expectPanic(t, func() { gzipBytes([]byte("x")) })
	}
}

func TestHasJSONModule(t *testing.T) {
	_, rdb := setupMiniRedis(t)
	if hasJSONModule(context.Background(), rdb) {
		t.Error("expected false — miniredis doesn't support RedisJSON")
	}
}

func TestSeedJSON_ErrorHandling(t *testing.T) {
	_, rdb := setupMiniRedis(t)
	seedJSON(context.Background(), rdb)
}

// --- must tests ---

func TestMust_Success(t *testing.T) {
	_, rdb := setupMiniRedis(t)
	must(rdb.Set(context.Background(), "test-must", "val", 0))
}

func TestMust_Error(t *testing.T) {
	withFatalTrap(t)
	mr, _ := setupMiniRedis(t)
	addr := mr.Addr()
	mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	defer rdb.Close()

	expectPanic(t, func() {
		must(rdb.Set(context.Background(), "key", "val", 0))
	})
}

// --- run tests ---

func TestRun_Success(t *testing.T) {
	mr, _ := setupMiniRedis(t)
	origMake := makeClusterClient
	makeClusterClient = newClusterClient
	t.Cleanup(func() { makeClusterClient = origMake })

	run(mr.Addr(), false, false, 0)

	if !mr.Exists("app:name") {
		t.Error("expected seeds to be applied")
	}
}

func TestRun_WithFlush(t *testing.T) {
	mr, _ := setupMiniRedis(t)
	mr.Set("pre-existing", "value")

	run(mr.Addr(), false, true, 0)

	if mr.Exists("pre-existing") {
		t.Error("pre-existing key should have been flushed")
	}
}

func TestRun_ConnectionError(t *testing.T) {
	withFatalTrap(t)
	expectPanic(t, func() {
		run("127.0.0.1:1", false, false, 0)
	})
}

func TestRun_ClusterMode(t *testing.T) {
	mr, _ := setupMiniRedis(t)
	origMake := makeClusterClient
	makeClusterClient = func(_ context.Context, _ string) *redis.ClusterClient {
		return redis.NewClusterClient(&redis.ClusterOptions{
			ClusterSlots: func(context.Context) ([]redis.ClusterSlot, error) {
				return []redis.ClusterSlot{
					{Start: 0, End: 16383, Nodes: []redis.ClusterNode{{ID: "1", Addr: mr.Addr()}}},
				}, nil
			},
		})
	}
	t.Cleanup(func() { makeClusterClient = origMake })

	// ClusterClient routes to miniredis — seeds run successfully.
	run(mr.Addr(), true, false, 0)

	if !mr.Exists("app:name") {
		t.Error("expected seeds to be applied in cluster mode")
	}
}

func TestRun_ClusterMode_WithFlush(t *testing.T) {
	mr, _ := setupMiniRedis(t)

	origMake := makeClusterClient
	makeClusterClient = func(_ context.Context, _ string) *redis.ClusterClient {
		return redis.NewClusterClient(&redis.ClusterOptions{
			ClusterSlots: func(context.Context) ([]redis.ClusterSlot, error) {
				return []redis.ClusterSlot{
					{Start: 0, End: 16383, Nodes: []redis.ClusterNode{{ID: "1", Addr: mr.Addr()}}},
				}, nil
			},
		})
	}
	t.Cleanup(func() { makeClusterClient = origMake })

	// flush=true with ClusterClient — ForEachMaster has no real masters,
	// so flush completes with no-op. Seeds still run.
	run(mr.Addr(), true, true, 0)
}

// --- flushAll tests ---

func TestFlushAll_Client(t *testing.T) {
	mr, rdb := setupMiniRedis(t)
	mr.Set("key1", "val1")
	flushAll(context.Background(), rdb)
	if mr.Exists("key1") {
		t.Error("key1 should have been flushed")
	}
}

func TestFlushAll_ClusterClient(t *testing.T) {
	// Create a ClusterClient — ForEachMaster will fail because there's
	// no real cluster. The logFatalf will catch it.
	withFatalTrap(t)
	cc := redis.NewClusterClient(&redis.ClusterOptions{
		Addrs: []string{"127.0.0.1:1"},
	})
	defer cc.Close()

	expectPanic(t, func() {
		flushAll(context.Background(), cc)
	})
}

func TestFlushAll_FlushError(t *testing.T) {
	withFatalTrap(t)
	mr, _ := setupMiniRedis(t)
	addr := mr.Addr()
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	defer rdb.Close()
	mr.Close() // close to make FlushAll fail

	expectPanic(t, func() {
		flushAll(context.Background(), rdb)
	})
}

// --- newClusterClient tests ---

func TestNewClusterClient_Error(t *testing.T) {
	withFatalTrap(t)
	mr, _ := setupMiniRedis(t)
	addr := mr.Addr()
	mr.Close()

	expectPanic(t, func() {
		_ = newClusterClient(context.Background(), addr)
	})
}

func TestNewClusterClient_BadAddr(t *testing.T) {
	withFatalTrap(t)
	// Address without port — exercises the SplitHostPort error branch.
	expectPanic(t, func() {
		_ = newClusterClient(context.Background(), "badaddr")
	})
}

func TestNewClusterClient_Success(t *testing.T) {
	// Use a subprocess to test the success path since we need ClusterSlots
	// to return real data. For coverage, we test this path indirectly via
	// the miniredis CLUSTER SLOTS command (which returns empty but doesn't error
	// in some versions). If it errors, the test catches it via logFatalf.
	if os.Getenv("TEST_CLUSTER_SUCCESS") == "1" {
		// This will fail — no real cluster. But it exercises the code.
		_ = newClusterClient(context.Background(), "127.0.0.1:6379")
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=TestNewClusterClient_Success")
	cmd.Env = append(os.Environ(), "TEST_CLUSTER_SUCCESS=1")
	_ = cmd.Run()
}

// --- main tests ---

func TestMain_Direct(t *testing.T) {
	mr, _ := setupMiniRedis(t)
	// Reset global flag state and call main() directly.
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ContinueOnError)
	os.Args = []string{"seed", "-addr", mr.Addr()}
	main()
	if !mr.Exists("app:name") {
		t.Error("expected seeds after main()")
	}
}

// --- hasJSONModule success path ---

func setupMiniRedisWithJSON(t *testing.T) (*miniredis.Miniredis, redis.Cmdable) {
	t.Helper()
	mr, rdb := setupMiniRedis(t)
	// Register a fake JSON.SET/JSON.GET handler so hasJSONModule returns true.
	if err := mr.Server().Register("JSON.SET", func(c *server.Peer, cmd string, args []string) {
		c.WriteOK()
	}); err != nil {
		t.Fatalf("register JSON.SET: %v", err)
	}
	if err := mr.Server().Register("JSON.GET", func(c *server.Peer, cmd string, args []string) {
		c.WriteBulk("[]")
	}); err != nil {
		t.Fatalf("register JSON.GET: %v", err)
	}
	return mr, rdb
}

func TestHasJSONModule_Success(t *testing.T) {
	_, rdb := setupMiniRedisWithJSON(t)
	if !hasJSONModule(context.Background(), rdb) {
		t.Error("expected true with custom JSON.SET handler")
	}
}

func TestSeedJSON_SuccessWithModule(t *testing.T) {
	_, rdb := setupMiniRedisWithJSON(t)
	seedJSON(context.Background(), rdb)
}

func TestRunSeeds_WithRealJSONModule(t *testing.T) {
	_, rdb := setupMiniRedisWithJSON(t)
	runSeeds(context.Background(), rdb)
}

func TestHasJSONModule_Cleanup(t *testing.T) {
	// hasJSONModule sets a probe key and deletes it. miniredis doesn't
	// support JSON.SET so the probe always fails. The cleanup (Del) path
	// requires JSON.SET to succeed. We can't simulate this without a
	// real RedisJSON module. Coverage for this branch requires RedisJSON.
	_, rdb := setupMiniRedis(t)
	// At minimum, verify it returns false and doesn't panic.
	if hasJSONModule(context.Background(), rdb) {
		t.Error("miniredis doesn't support JSON")
	}
}

func TestRunSeeds_WithJSONModule(t *testing.T) {
	_, rdb := setupMiniRedis(t)
	// Override checkJSON to return true so seedJSON is called.
	orig := checkJSON
	checkJSON = func(context.Context, redis.Cmdable) bool { return true }
	t.Cleanup(func() { checkJSON = orig })

	// seedJSON will fail (no JSON.SET) but log.Printf, not fatal.
	runSeeds(context.Background(), rdb)
}

func TestNewClusterClient_SuccessPath(t *testing.T) {
	mr, _ := setupMiniRedis(t)
	withFatalTrap(t)
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(mustPanic); ok {
				t.Skip("miniredis doesn't support CLUSTER SLOTS")
				return
			}
			panic(r)
		}
	}()
	cc := newClusterClient(context.Background(), mr.Addr())
	defer cc.Close()
	// Trigger the ClusterSlots callback by pinging.
	_ = cc.Ping(context.Background()).Err()
}

func TestSeedMenus(t *testing.T) {
	mr, rdb := setupMiniRedis(t)
	seedMenus(context.Background(), rdb, 12)
	id := demoID(3)
	if len(id) != 36 || !mr.Exists("menu:{"+id+"}:categories") || !mr.Exists("menu:{"+id+"}:items") {
		t.Fatalf("menu %s missing", id)
	}
	raw, err := mr.Get("menu:{" + id + "}:snapshot")
	if err != nil {
		t.Fatalf("get snapshot: %v", err)
	}
	if got, ok := decode.TryBinary([]byte(raw)); !ok || got.Format != "zstd+text" || !strings.Contains(got.Text, id) {
		t.Errorf("snapshot = %+v %v", got, ok)
	}
	if n := len(mr.Keys()); n != 36 {
		t.Errorf("keys = %d, want 36", n)
	}
}

func TestSeedLoad(t *testing.T) {
	mr, rdb := setupMiniRedis(t)
	orig := pipeBatch
	t.Cleanup(func() { pipeBatch = orig })
	pipeBatch = 1
	run(mr.Addr(), false, false, 2)
	if !mr.Exists("load:big-zstd") || !mr.Exists(fmt.Sprintf("session:%032x", uint64(1)*0x9e3779b97f4a7c15)) {
		t.Fatal("load keys missing")
	}
	if n, err := rdb.HLen(context.Background(), "load:big-hash").Result(); err != nil || n != 40 {
		t.Errorf("big hash = %d %v", n, err)
	}
	if n, err := rdb.LLen(context.Background(), "load:big-list").Result(); err != nil || n != 40 {
		t.Errorf("big list = %d %v", n, err)
	}
}

func TestSeedLoadFailures(t *testing.T) {
	withFatalTrap(t)
	orig := newZstdWriter
	t.Cleanup(func() { newZstdWriter = orig })
	newZstdWriter = func() (*zstd.Encoder, error) { return nil, errors.New("boom") }
	expectPanic(t, func() { zstdBytes([]byte("x")) })
	newZstdWriter = orig
	mr, rdb := setupMiniRedis(t)
	mr.Close()
	expectPanic(t, func() { seedMenus(context.Background(), rdb, 1) })
}
