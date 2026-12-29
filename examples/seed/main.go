// Command seed populates Redis instances started by the example docker-compose
// files with sample data covering every data type. Run with:
//
//	go run ./examples/seed                          # standalone (localhost:6379)
//	go run ./examples/seed -addr localhost:6380 -cluster  # cluster
//	go run ./examples/seed -load 50000              # plus a large load-test keyspace
package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"time"
	"unicode/utf8"

	"github.com/klauspost/compress/s2"
	"github.com/klauspost/compress/zstd"
	"github.com/redis/go-redis/v9"
	"google.golang.org/protobuf/encoding/protowire"
)

func main() {
	addr := flag.String("addr", "localhost:6379", "Redis address (host:port)")
	cluster := flag.Bool("cluster", false, "Connect in cluster mode")
	flush := flag.Bool("flush", false, "Flush all data before seeding")
	load := flag.Int("load", 0, "Also write a load-test keyspace of this many menus and sessions plus huge collections")
	flag.Parse()

	run(*addr, *cluster, *flush, *load)
}

func run(addr string, cluster, flush bool, load int) {
	ctx := context.Background()

	var rdb redis.Cmdable
	if cluster {
		rdb = makeClusterClient(ctx, addr)
	} else {
		rdb = redis.NewClient(&redis.Options{Addr: addr})
	}

	if err := rdb.(interface {
		Ping(context.Context) *redis.StatusCmd
	}).Ping(ctx).Err(); err != nil {
		logFatalf("cannot connect to %s: %v", addr, err)
	}
	fmt.Printf("Connected to %s\n", addr)

	if flush {
		flushAll(ctx, rdb)
	}

	runSeeds(ctx, rdb)
	if load > 0 {
		seedLoad(ctx, rdb, load)
	}
}

func flushAll(ctx context.Context, rdb redis.Cmdable) {
	switch c := rdb.(type) {
	case *redis.Client:
		if err := c.FlushAll(ctx).Err(); err != nil {
			logFatalf("flush failed: %v", err)
		}
	case *redis.ClusterClient:
		if err := c.ForEachMaster(ctx, func(ctx context.Context, client *redis.Client) error {
			return client.FlushAll(ctx).Err()
		}); err != nil {
			logFatalf("flush failed: %v", err)
		}
	}
	fmt.Println("Flushed existing data")
}

func runSeeds(ctx context.Context, rdb redis.Cmdable) {
	seedStrings(ctx, rdb)
	seedLists(ctx, rdb)
	seedSets(ctx, rdb)
	seedSortedSets(ctx, rdb)
	seedHashes(ctx, rdb)
	seedStreams(ctx, rdb)
	seedHyperLogLog(ctx, rdb)
	seedBitmaps(ctx, rdb)
	seedGeo(ctx, rdb)
	seedTTLKeys(ctx, rdb)
	seedNestedKeys(ctx, rdb)
	seedJSONStrings(ctx, rdb)
	seedProtobuf(ctx, rdb)
	seedGzipKryo(ctx, rdb)
	seedMenus(ctx, rdb, 12)
	if checkJSON(ctx, rdb) {
		seedJSON(ctx, rdb)
	} else {
		fmt.Println("  json (native): skipped — RedisJSON module not available")
	}

	fmt.Println("Done — seeding complete")
}

// newClusterClient creates a cluster client that remaps node addresses from
// Docker-internal IPs to the provided host. This is needed because cluster
// nodes running in Docker advertise their container IPs (172.x.x.x) which
// are unreachable from the host.
func newClusterClient(ctx context.Context, addr string) *redis.ClusterClient {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}

	// Discover slot-to-port mapping from the seed node, then rewrite
	// the advertised addresses to use the provided host.
	node := redis.NewClient(&redis.Options{Addr: addr})
	defer node.Close()

	slots, err := node.ClusterSlots(ctx).Result()
	if err != nil {
		logFatalf("cannot read cluster slots from %s: %v", addr, err)
	}

	for i := range slots {
		for j := range slots[i].Nodes {
			_, port, _ := net.SplitHostPort(slots[i].Nodes[j].Addr)
			slots[i].Nodes[j].Addr = net.JoinHostPort(host, port)
		}
	}

	return redis.NewClusterClient(&redis.ClusterOptions{
		ClusterSlots: func(context.Context) ([]redis.ClusterSlot, error) {
			return slots, nil
		},
	})
}

func seedStrings(ctx context.Context, rdb redis.Cmdable) {
	data := map[string]string{
		"app:name":            "redis-tui",
		"app:version":         "1.0.17",
		"app:env":             "development",
		"feature:dark-mode":   "enabled",
		"feature:beta-search": "disabled",
		"counter:visits":      "48291",
		"counter:errors":      "17",
		"counter:signups":     "3042",
		"msg:welcome":         "Welcome to Redis TUI! Browse, edit, and monitor your data.",
		"msg:motd":            "Tip: press ? for help, / to filter keys",
	}
	for k, v := range data {
		must(rdb.Set(ctx, k, v, 0))
	}
	fmt.Printf("  strings:      %d keys\n", len(data))
}

func seedLists(ctx context.Context, rdb redis.Cmdable) {
	must(rdb.RPush(ctx, "queue:emails", "alice@example.com", "bob@example.com", "carol@example.com", "dave@example.com", "eve@example.com"))
	must(rdb.RPush(ctx, "queue:jobs", "resize-image:42", "send-invoice:108", "generate-report:7", "cleanup-cache:1"))
	must(rdb.RPush(ctx, "log:events", "user.login", "page.view", "item.purchase", "user.logout", "page.view", "user.login", "error.500"))
	fmt.Println("  lists:        3 keys")
}

func seedSets(ctx context.Context, rdb redis.Cmdable) {
	must(rdb.SAdd(ctx, "tags:popular", "go", "redis", "tui", "docker", "kubernetes", "terraform", "postgres"))
	must(rdb.SAdd(ctx, "online:users", "alice", "bob", "carol", "dave"))
	must(rdb.SAdd(ctx, "permissions:admin", "users.read", "users.write", "keys.delete", "config.edit", "server.restart"))
	fmt.Println("  sets:         3 keys")
}

func seedSortedSets(ctx context.Context, rdb redis.Cmdable) {
	leaderboard := []redis.Z{
		{Score: 9850, Member: "alice"},
		{Score: 8720, Member: "bob"},
		{Score: 7600, Member: "carol"},
		{Score: 6100, Member: "dave"},
		{Score: 5430, Member: "eve"},
		{Score: 4200, Member: "frank"},
		{Score: 3100, Member: "grace"},
		{Score: 1900, Member: "heidi"},
	}
	must(rdb.ZAdd(ctx, "leaderboard:weekly", leaderboard...))

	latency := []redis.Z{
		{Score: 12.4, Member: "us-east-1"},
		{Score: 18.7, Member: "us-west-2"},
		{Score: 45.2, Member: "eu-west-1"},
		{Score: 89.1, Member: "ap-southeast-1"},
		{Score: 120.5, Member: "sa-east-1"},
	}
	must(rdb.ZAdd(ctx, "metrics:latency-p99", latency...))
	fmt.Println("  sorted sets:  2 keys")
}

func seedHashes(ctx context.Context, rdb redis.Cmdable) {
	users := []struct {
		key    string
		fields map[string]any
	}{
		{"user:1001", map[string]any{"name": "Alice Johnson", "email": "alice@example.com", "role": "admin", "created": "2024-01-15", "logins": "142"}},
		{"user:1002", map[string]any{"name": "Bob Smith", "email": "bob@example.com", "role": "editor", "created": "2024-03-22", "logins": "87"}},
		{"user:1003", map[string]any{"name": "Carol Williams", "email": "carol@example.com", "role": "viewer", "created": "2024-06-10", "logins": "23"}},
	}
	for _, u := range users {
		must(rdb.HSet(ctx, u.key, u.fields))
	}

	must(rdb.HSet(ctx, "config:app", map[string]any{
		"max_connections": "100",
		"timeout_ms":      "5000",
		"retry_count":     "3",
		"log_level":       "info",
		"cache_ttl":       "3600",
	}))

	must(rdb.HSet(ctx, "session:abc123", map[string]any{
		"user_id":    "1001",
		"ip":         "192.168.1.42",
		"user_agent": "Mozilla/5.0",
		"created_at": time.Now().Add(-2 * time.Hour).Format(time.RFC3339),
	}))
	fmt.Println("  hashes:       5 keys")
}

func seedStreams(ctx context.Context, rdb redis.Cmdable) {
	events := []map[string]any{
		{"action": "login", "user": "alice", "ip": "10.0.0.1"},
		{"action": "page_view", "user": "alice", "path": "/dashboard"},
		{"action": "login", "user": "bob", "ip": "10.0.0.2"},
		{"action": "api_call", "user": "bob", "endpoint": "/api/keys", "status": "200"},
		{"action": "page_view", "user": "alice", "path": "/settings"},
		{"action": "logout", "user": "bob", "ip": "10.0.0.2"},
	}
	for _, e := range events {
		must(rdb.XAdd(ctx, &redis.XAddArgs{Stream: "stream:activity", Values: e}))
	}
	fmt.Println("  streams:      1 key")
}

func seedHyperLogLog(ctx context.Context, rdb redis.Cmdable) {
	visitors := make([]any, 20)
	for i := range visitors {
		visitors[i] = fmt.Sprintf("user:%d", 1000+i)
	}
	must(rdb.PFAdd(ctx, "hll:unique-visitors", visitors...))

	pages := make([]any, 15)
	for i := range pages {
		pages[i] = fmt.Sprintf("/page/%d", i+1)
	}
	must(rdb.PFAdd(ctx, "hll:unique-pages", pages...))
	fmt.Println("  hyperloglog:  2 keys")
}

func seedBitmaps(ctx context.Context, rdb redis.Cmdable) {
	// Simulate daily active users — set bits for user IDs that were active
	activeUsers := []int64{1, 5, 12, 27, 42, 100, 128, 200, 350, 500}
	for _, offset := range activeUsers {
		must(rdb.SetBit(ctx, "bitmap:user-activity:2024-01-15", offset, 1))
	}

	// Simulate feature flags — each bit position represents a feature
	featureFlags := []int64{0, 2, 5, 7} // features 0, 2, 5, 7 enabled
	for _, offset := range featureFlags {
		must(rdb.SetBit(ctx, "bitmap:feature-flags", offset, 1))
	}
	fmt.Println("  bitmaps:      2 keys")
}

func seedGeo(ctx context.Context, rdb redis.Cmdable) {
	offices := []*redis.GeoLocation{
		{Name: "New York", Longitude: -74.0060, Latitude: 40.7128},
		{Name: "London", Longitude: -0.1276, Latitude: 51.5074},
		{Name: "Tokyo", Longitude: 139.6917, Latitude: 35.6895},
		{Name: "Sydney", Longitude: 151.2093, Latitude: -33.8688},
		{Name: "San Francisco", Longitude: -122.4194, Latitude: 37.7749},
	}
	must(rdb.GeoAdd(ctx, "geo:offices", offices...))

	restaurants := []*redis.GeoLocation{
		{Name: "Pizza Palace", Longitude: -73.9857, Latitude: 40.7484},
		{Name: "Sushi Garden", Longitude: -73.9712, Latitude: 40.7614},
		{Name: "Taco Town", Longitude: -73.9934, Latitude: 40.7505},
		{Name: "Burger Barn", Longitude: -73.9787, Latitude: 40.7527},
		{Name: "Noodle House", Longitude: -73.9862, Latitude: 40.7559},
		{Name: "Café Central", Longitude: -73.9814, Latitude: 40.7681},
	}
	must(rdb.GeoAdd(ctx, "geo:restaurants", restaurants...))
	fmt.Println("  geo:          2 keys")
}

func seedTTLKeys(ctx context.Context, rdb redis.Cmdable) {
	ttls := []struct {
		key string
		val string
		ttl time.Duration
	}{
		{"cache:homepage", "<html>cached homepage</html>", 5 * time.Minute},
		{"cache:api:users", `[{"id":1},{"id":2}]`, 2 * time.Minute},
		{"ratelimit:10.0.0.1", "47", 60 * time.Second},
		{"lock:deploy", "worker-3", 30 * time.Second},
		{"temp:upload:xyz", "pending", 10 * time.Minute},
	}
	for _, t := range ttls {
		must(rdb.Set(ctx, t.key, t.val, t.ttl))
	}
	fmt.Printf("  ttl keys:     %d keys\n", len(ttls))
}

func seedNestedKeys(ctx context.Context, rdb redis.Cmdable) {
	keys := map[string]string{
		"api:v1:auth:token":      "abc-123-xyz",
		"api:v1:auth:refresh":    "ref-456",
		"api:v1:users:count":     "3042",
		"api:v1:users:active":    "891",
		"api:v2:auth:token":      "v2-token-789",
		"api:v2:users:count":     "3042",
		"db:primary:host":        "10.0.1.10",
		"db:primary:port":        "5432",
		"db:replica:host":        "10.0.1.11",
		"db:replica:port":        "5432",
		"service:web:status":     "running",
		"service:web:uptime":     "48h",
		"service:worker:status":  "running",
		"service:worker:pending": "12",
	}
	for k, v := range keys {
		must(rdb.Set(ctx, k, v, 0))
	}
	fmt.Printf("  nested keys:  %d keys\n", len(keys))
}

func seedJSONStrings(ctx context.Context, rdb redis.Cmdable) {
	jsons := map[string]string{
		"json:user-profile": `{"id":1001,"name":"Alice Johnson","preferences":{"theme":"dark","language":"en","notifications":true},"tags":["admin","beta"]}`,
		"json:api-response": fmt.Sprintf(`{"status":"ok","data":{"items":[{"id":1,"name":"Widget"},{"id":2,"name":"Gadget"}],"total":2},"timestamp":"%s"}`, time.Now().Format(time.RFC3339)),
		"json:error-log":    `{"level":"error","message":"connection timeout","code":504,"details":{"host":"10.0.1.5","port":6379,"retry":3}}`,
	}
	for k, v := range jsons {
		must(rdb.Set(ctx, k, v, 0))
	}
	fmt.Printf("  json strings: %d keys\n", len(jsons))
}

func seedProtobuf(ctx context.Context, rdb redis.Cmdable) {
	user := protoJoin(
		protoString(1, "Alice Johnson"),
		protoString(2, "alice@example.com"),
		protoVarint(3, 1001),
		protoNested(4, protoJoin(protoString(1, "dark"), protoString(2, "en"))),
	)
	must(rdb.Set(ctx, "pb:user-profile", user, 0))

	delivery := protoJoin(
		protoString(1, "rst-demo:DELIVERY"),
		protoString(3, "America/Toronto"),
		protoVarint(5, 42),
	)
	must(rdb.Set(ctx, "pb:delivery", delivery, 0))

	menu := protoJoin(
		protoString(1, "menu-id"),
		protoNested(4, protoJoin(
			protoString(1, "cat-1"),
			protoNested(2, protoJoin(protoString(1, "item-1"), protoString(2, "Margherita"))),
		)),
	)
	must(rdb.Set(ctx, "pb:s2:menu", s2.Encode(nil, menu), 0))

	session := protoJoin(
		protoString(1, "sess-abc123"),
		protoVarint(2, 1001),
		protoString(3, "192.168.1.42"),
		protoNested(4, protoJoin(protoString(1, "web"), protoVarint(2, 1))),
	)
	must(rdb.Set(ctx, "pb:s2:session", s2.Encode(nil, session), 0))

	fmt.Println("  protobuf:     4 keys (2 raw, 2 s2+protobuf)")
}

func protoJoin(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func protoString(num protowire.Number, s string) []byte {
	var b []byte
	b = protowire.AppendTag(b, num, protowire.BytesType)
	b = protowire.AppendString(b, s)
	return b
}

func protoVarint(num protowire.Number, v uint64) []byte {
	var b []byte
	b = protowire.AppendTag(b, num, protowire.VarintType)
	b = protowire.AppendVarint(b, v)
	return b
}

func protoNested(num protowire.Number, inner []byte) []byte {
	var b []byte
	b = protowire.AppendTag(b, num, protowire.BytesType)
	b = protowire.AppendBytes(b, inner)
	return b
}

// demoBook is a catalog entry for the gzip-compressed Kryo-style demo payloads.
type demoBook struct {
	id, title, blurb, genre string
}

var demoBooks = []demoBook{
	{"9b2e4f61-3c7a-4d58-8e19-a4f0c6b2d371", "The Glass Orchard", "A botanist inherits a greenhouse – and the secrets growing inside it.", "Mystery"},
	{"a3c5e702-4d8b-4e69-9f2a-b5017d3c4e82", "Northern Lights Atlas", "Forty maps of the aurora – charted across three winters.", "Science"},
	{"b4d6f813-5e9c-4f7a-a03b-c6128e4d5f93", "Quiet Engines", "Short stories about the machines that keep a small town running.", "Fiction"},
	{"c5e70924-6fad-408b-b14c-d7239f5e60a4", "Salt and Cedar", "A coastal cookbook built around one wood-fired oven.", "Cooking"},
	{"d6f81a35-70be-419c-825d-e834a06f71b5", "The Long Tide", "Two sisters run a lighthouse through the storm of the century.", "Fiction"},
}

const demoShelf = "e7092b46-81cf-42ad-936e-f945b1708c26"

// kryoStr encodes s the way Kryo writes a UTF-8 string: a varint of len+1 flagged 0x80, then the text.
func kryoStr(s string) []byte {
	v := utf8.RuneCountInString(s) + 1
	b := []byte{0x80 | byte(v&0x3f)}
	if v >>= 6; v > 0 {
		b[0] |= 0x40
		for v >= 0x80 {
			b = append(b, byte(v&0x7f)|0x80)
			v >>= 7
		}
		b = append(b, byte(v))
	}
	return append(b, s...)
}

// kryoClass encodes a class name as Kryo ASCII, marking the last character with the high bit.
func kryoClass(name string) []byte {
	b := append([]byte{0x01, 0x00}, name...)
	b[len(b)-1] |= 0x80
	return append(b, 0x01, 0x00)
}

// gzipBytes compresses b with gzip.
func gzipBytes(b []byte) []byte {
	var buf bytes.Buffer
	w := newGzipWriter(&buf)
	if _, err := w.Write(b); err != nil {
		logFatalf("gzip write failed: %v", err)
	}
	if err := w.Close(); err != nil {
		logFatalf("gzip close failed: %v", err)
	}
	return buf.Bytes()
}

// demoBookPayload builds the Kryo-style bytes for one book.
func demoBookPayload(bk demoBook) []byte {
	b := kryoClass("com.example.library.dto.BookDto")
	for _, s := range []string{bk.id, bk.title, bk.blurb, "https://cdn.example.com/covers/" + bk.id[:8] + ".jpg", bk.genre} {
		b = append(append(b, kryoStr(s)...), 0x01)
	}
	return b
}

// seedGzipKryo stores gzip-compressed Kryo-style values: a catalog snapshot string and a per-shelf hash.
func seedGzipKryo(ctx context.Context, rdb redis.Cmdable) {
	snapshot := append(kryoStr("48213"), 0x01)
	snapshot = append(snapshot, kryoClass("com.example.library.dto.ShelfDto")...)
	snapshot = append(append(snapshot, kryoStr(demoShelf)...), 0x01)
	genres := kryoClass("com.example.library.dto.GenreDto")
	seen := map[string]bool{}
	for _, bk := range demoBooks {
		snapshot = append(snapshot, demoBookPayload(bk)...)
		if !seen[bk.genre] {
			seen[bk.genre] = true
			genres = append(append(genres, kryoStr(bk.genre)...), 0x01)
		}
	}
	must(rdb.Set(ctx, "library:v1:catalog:"+demoShelf, gzipBytes(snapshot), 0))

	fields := []any{"genres", gzipBytes(genres)}
	for _, bk := range demoBooks {
		fields = append(fields, "book:"+bk.id, gzipBytes(demoBookPayload(bk)))
	}
	must(rdb.HSet(ctx, "library:v1:shelf:"+demoShelf, fields...))
	fmt.Printf("  gzip+kryo:    2 keys (%d books)\n", len(demoBooks))
}

func hasJSONModule(ctx context.Context, rdb redis.Cmdable) bool {
	// Probe with a throwaway key to see if JSON.SET is available
	pipe := rdb.Pipeline()
	pipe.Do(ctx, "JSON.SET", "__redis_tui_probe__", "$", `"probe"`)
	_, err := pipe.Exec(ctx)
	if err != nil {
		return false
	}
	// Clean up probe key
	rdb.Del(ctx, "__redis_tui_probe__")
	return true
}

func seedJSON(ctx context.Context, rdb redis.Cmdable) {
	jsons := map[string]string{
		"rjson:config":          `{"max_retries":3,"timeout_ms":5000,"features":{"dark_mode":true,"beta":false},"allowed_origins":["https://example.com","https://app.example.com"]}`,
		"rjson:user-settings":   `{"user_id":1001,"theme":"dark","language":"en","notifications":{"email":true,"push":false,"sms":false},"dashboard":{"widgets":["metrics","logs","alerts"],"refresh_interval":30}}`,
		"rjson:product-catalog": `{"products":[{"id":1,"name":"Widget Pro","price":29.99,"tags":["electronics","gadget"]},{"id":2,"name":"Super Gadget","price":49.99,"tags":["electronics","premium"]},{"id":3,"name":"Basic Tool","price":9.99,"tags":["tools","basic"]}],"updated_at":"2025-01-15T10:30:00Z"}`,
	}
	pipe := rdb.Pipeline()
	for k, v := range jsons {
		pipe.Do(ctx, "JSON.SET", k, "$", v)
	}
	_, err := pipe.Exec(ctx)
	if err != nil {
		log.Printf("  json (native): failed to seed (%v)", err)
		return
	}
	fmt.Printf("  json (native): %d keys\n", len(jsons))
}

// demoHex returns 32 stable hex characters derived from s.
func demoHex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:16])
}

// demoID returns a stable UUID-shaped id for the i-th generated record.
func demoID(i int) string {
	h := demoHex(fmt.Sprint("menu", i))
	return h[0:8] + "-" + h[8:12] + "-4" + h[13:16] + "-8" + h[17:20] + "-" + h[20:32]
}

// zstdBytes compresses b with zstd.
func zstdBytes(b []byte) []byte {
	enc, err := newZstdWriter()
	if err != nil {
		logFatalf("zstd writer failed: %v", err)
	}
	defer enc.Close()
	return enc.EncodeAll(b, nil)
}

// seedMenus stores n menus as menu:{id}:categories and :items hashes plus a zstd-compressed :snapshot.
func seedMenus(ctx context.Context, rdb redis.Cmdable, n int) {
	pipe := rdb.Pipeline()
	for i := range n {
		id := demoID(i)
		key := "menu:{" + id + "}:"
		pipe.HSet(ctx, key+"categories", "g:mains", `{"name":"Mains","itemIds":["`+demoID(i+1000)+`"]}`, "g:drinks", `{"name":"Drinks","itemIds":["`+demoID(i+2000)+`"]}`)
		pipe.HSet(ctx, key+"items", "i:"+demoID(i+1000), fmt.Sprintf(`{"name":"Burger %d","price":%d}`, i, 899+i), "i:"+demoID(i+2000), fmt.Sprintf(`{"name":"Cola %d","price":%d}`, i, 199+i))
		pipe.Set(ctx, key+"snapshot", zstdBytes(fmt.Appendf(nil, `{"menuId":"%s","name":"Menu %d","categories":2,"items":2}`, id, i)), 0)
		if pipe.Len() >= pipeBatch {
			must(execPipe(ctx, pipe))
		}
	}
	must(execPipe(ctx, pipe))
	fmt.Printf("  menus:        %d keys (zstd snapshots)\n", 3*n)
}

// seedLoad writes a large keyspace for load tests: n menus, n sessions, and huge hash, list, zset and zstd values.
func seedLoad(ctx context.Context, rdb redis.Cmdable, n int) {
	seedMenus(ctx, rdb, n)
	pipe := rdb.Pipeline()
	for i := range n {
		pipe.Set(ctx, "session:"+demoHex(fmt.Sprint("session", i)), "active", time.Hour)
		if pipe.Len() >= pipeBatch {
			must(execPipe(ctx, pipe))
		}
	}
	big := 20 * n
	for i := range big {
		pipe.HSet(ctx, "load:big-hash", fmt.Sprintf("field:%07d", i), fmt.Sprintf(`{"id":%d,"name":"item %d","tags":["a","b"]}`, i, i))
		pipe.RPush(ctx, "load:big-list", fmt.Sprintf("entry %d", i))
		pipe.ZAdd(ctx, "load:big-zset", redis.Z{Score: float64(i), Member: fmt.Sprintf("member:%d", i)})
		if pipe.Len() >= pipeBatch {
			must(execPipe(ctx, pipe))
		}
	}
	must(execPipe(ctx, pipe))
	var text bytes.Buffer
	for i := range 40 * n {
		fmt.Fprintf(&text, `{"line":%d,"value":"%s"}`+"\n", i, demoID(i))
	}
	must(rdb.Set(ctx, "load:big-zstd", zstdBytes(text.Bytes()), 0))
	fmt.Printf("  load test:    %d keys, %d-entry hash/list/zset, %d KB zstd text\n", 4*n+4, big, text.Len()>>10)
}

// execPipe runs the queued commands and reports the first error as a command result.
func execPipe(ctx context.Context, pipe redis.Pipeliner) *redis.StatusCmd {
	_, err := pipe.Exec(ctx)
	cmd := redis.NewStatusCmd(ctx)
	if err != nil && err != redis.Nil {
		cmd.SetErr(err)
	}
	return cmd
}

// Overridable in tests.
var (
	logFatalf         = log.Fatalf
	makeClusterClient = newClusterClient
	checkJSON         = hasJSONModule
	newGzipWriter     = func(w io.Writer) io.WriteCloser { return gzip.NewWriter(w) }
	newZstdWriter     = func() (*zstd.Encoder, error) { return zstd.NewWriter(nil) }
	pipeBatch         = 1000
)

func must(cmd interface{ Err() error }) {
	if cmd.Err() != nil {
		logFatalf("redis command failed: %v", cmd.Err())
	}
}
