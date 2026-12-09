package redis

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/davidbudnick/redis-tui/internal/types"
	"github.com/redis/go-redis/v9"
)

// GetServerInfo returns server information
func (c *Client) GetServerInfo() (types.ServerInfo, error) {
	info, err := c.cmdable().Info(c.ctx).Result()
	if err != nil {
		return types.ServerInfo{}, err
	}

	var serverInfo types.ServerInfo

	for line := range strings.SplitSeq(info, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}

		key, value := parts[0], parts[1]
		switch key {
		case "redis_version":
			serverInfo.Version = value
		case "redis_mode":
			serverInfo.Mode = value
		case "os":
			serverInfo.OS = value
		case "used_memory_human":
			serverInfo.UsedMemory = value
		case "used_memory_peak_human":
			serverInfo.PeakMemory = value
		case "connected_clients":
			serverInfo.Clients = value
		case "uptime_in_seconds":
			if secs, err := strconv.Atoi(value); err == nil {
				serverInfo.Uptime = (time.Duration(secs) * time.Second).String()
			}
		case "cluster_enabled":
			serverInfo.ClusterMode = value == "1"
		case "mem_fragmentation_ratio":
			serverInfo.MemFragRatio = value
		case "total_commands_processed":
			serverInfo.TotalCommands = value
		case "aof_enabled":
			serverInfo.AOFEnabled = value == "1"
		}
	}

	dbInfo, err := c.cmdable().DBSize(c.ctx).Result()
	if err == nil {
		serverInfo.TotalKeys = strconv.FormatInt(dbInfo, 10)
	}

	return serverInfo, nil
}

// GetMemoryStats returns memory statistics
func (c *Client) GetMemoryStats() (types.MemoryStats, error) {
	var stats types.MemoryStats
	stats.ByType = make(map[types.KeyType]int64)

	info, err := c.cmdable().Info(c.ctx, "memory").Result()
	if err != nil {
		return stats, err
	}

	for line := range strings.SplitSeq(info, "\n") {
		parts := strings.SplitN(strings.TrimSpace(line), ":", 2)
		if len(parts) != 2 {
			continue
		}

		switch parts[0] {
		case "used_memory":
			stats.UsedMemory, _ = strconv.ParseInt(parts[1], 10, 64)
		case "used_memory_peak":
			stats.PeakMemory, _ = strconv.ParseInt(parts[1], 10, 64)
		case "mem_fragmentation_bytes":
			stats.FragmentedBytes, _ = strconv.ParseInt(parts[1], 10, 64)
		case "mem_fragmentation_ratio":
			stats.FragRatio, _ = strconv.ParseFloat(parts[1], 64)
		case "total_system_memory":
			stats.TotalMemory, _ = strconv.ParseInt(parts[1], 10, 64)
		}
	}

	stats.TopKeys = c.getTopKeysByMemory(20)

	return stats, nil
}

func (c *Client) getTopKeysByMemory(limit int) []types.KeyMemory {
	type keyMem struct {
		key    string
		typ    types.KeyType
		memory int64
	}

	maxSamples := limit * 5
	scannedKeys, err := c.scanLimited("*", 100, maxSamples)
	if err != nil || len(scannedKeys) == 0 {
		return nil
	}

	// Use pipeline to batch MemoryUsage and Type calls
	allKeys := make([]keyMem, 0, len(scannedKeys))
	chunkSize := 100
	for i := 0; i < len(scannedKeys); i += chunkSize {
		end := min(i+chunkSize, len(scannedKeys))
		keys := scannedKeys[i:end]

		pipe := c.pipeline()
		memCmds := make([]*redis.IntCmd, len(keys))
		typeCmds := make([]*redis.StatusCmd, len(keys))

		for j, key := range keys {
			memCmds[j] = pipe.MemoryUsage(c.ctx, key)
			typeCmds[j] = pipe.Type(c.ctx, key)
		}

		_, _ = pipe.Exec(c.ctx)

		for j, key := range keys {
			mem, memErr := memCmds[j].Result()
			if memErr != nil {
				continue
			}
			keyType, _ := typeCmds[j].Result()
			allKeys = append(allKeys, keyMem{
				key:    key,
				typ:    types.KeyType(keyType),
				memory: mem,
			})
		}
	}

	sort.Slice(allKeys, func(i, j int) bool {
		return allKeys[i].memory > allKeys[j].memory
	})

	result := make([]types.KeyMemory, 0, limit)
	for i := 0; i < len(allKeys) && i < limit; i++ {
		result = append(result, types.KeyMemory{
			Key:    allKeys[i].key,
			Type:   allKeys[i].typ,
			Memory: allKeys[i].memory,
		})
	}

	return result
}

// FlushDB flushes the current database
func (c *Client) FlushDB() error {
	return c.cmdable().FlushDB(c.ctx).Err()
}

// SlowLogGet returns slow log entries
func (c *Client) SlowLogGet(count int64) ([]types.SlowLogEntry, error) {
	result, err := c.cmdable().SlowLogGet(c.ctx, count).Result()
	if err != nil {
		return nil, err
	}

	entries := make([]types.SlowLogEntry, len(result))
	for i, log := range result {
		entries[i] = types.SlowLogEntry{
			ID:         log.ID,
			Timestamp:  log.Time,
			Duration:   log.Duration,
			Command:    strings.Join(log.Args, " "),
			Args:       log.Args,
			ClientAddr: log.ClientAddr,
			ClientName: log.ClientName,
		}
	}

	return entries, nil
}

// Eval executes a Lua script
func (c *Client) Eval(script string, keys []string, args ...any) (any, error) {
	return c.cmdable().Eval(c.ctx, script, keys, args...).Result()
}

// ClientList returns connected clients
func (c *Client) ClientList() ([]types.ClientInfo, error) {
	result, err := c.cmdable().ClientList(c.ctx).Result()
	if err != nil {
		return nil, err
	}

	var clients []types.ClientInfo

	for line := range strings.SplitSeq(result, "\n") {
		if line == "" {
			continue
		}

		client := types.ClientInfo{}

		for field := range strings.FieldsSeq(line) {
			parts := strings.SplitN(field, "=", 2)
			if len(parts) != 2 {
				continue
			}

			switch parts[0] {
			case "id":
				client.ID, _ = strconv.ParseInt(parts[1], 10, 64)
			case "addr":
				client.Addr = parts[1]
			case "name":
				client.Name = parts[1]
			case "age":
				age, _ := strconv.ParseInt(parts[1], 10, 64)
				client.Age = time.Duration(age) * time.Second
			case "idle":
				idle, _ := strconv.ParseInt(parts[1], 10, 64)
				client.Idle = time.Duration(idle) * time.Second
			case "flags":
				client.Flags = parts[1]
			case "db":
				client.DB, _ = strconv.Atoi(parts[1])
			case "cmd":
				client.Cmd = parts[1]
			case "sub":
				client.SubCount, _ = strconv.Atoi(parts[1])
			}
		}

		clients = append(clients, client)
	}

	return clients, nil
}

// ClusterNodes returns cluster node information
func (c *Client) ClusterNodes() ([]types.ClusterNode, error) {
	var result string
	var err error

	if c.isCluster {
		result, err = c.cluster.ClusterNodes(c.ctx).Result()
	} else {
		result, err = c.client.ClusterNodes(c.ctx).Result()
	}

	if err != nil {
		return nil, err
	}

	return parseClusterNodes(result), nil
}

func parseClusterNodes(result string) []types.ClusterNode {
	var nodes []types.ClusterNode

	for line := range strings.SplitSeq(result, "\n") {
		if line == "" {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) < 8 {
			continue
		}

		node := types.ClusterNode{
			ID:        fields[0],
			Addr:      fields[1],
			Flags:     fields[2],
			Master:    fields[3],
			LinkState: fields[7],
		}

		if len(fields) > 8 {
			node.Slots = strings.Join(fields[8:], " ")
		}

		nodes = append(nodes, node)
	}

	return nodes
}

// ClusterInfo returns cluster information string
func (c *Client) ClusterInfo() (string, error) {
	if c.isCluster {
		return c.cluster.ClusterInfo(c.ctx).Result()
	}
	return c.client.ClusterInfo(c.ctx).Result()
}

// ConfigGet returns Redis server configuration parameters matching the pattern
func (c *Client) ConfigGet(pattern string) (map[string]string, error) {
	return c.cmdable().ConfigGet(c.ctx, pattern).Result()
}

// ConfigSet sets a Redis server configuration parameter
func (c *Client) ConfigSet(param, value string) error {
	return c.cmdable().ConfigSet(c.ctx, param, value).Err()
}

// GetLiveMetrics returns real-time server metrics
func (c *Client) GetLiveMetrics() (types.LiveMetricsData, error) {
	info, err := c.cmdable().Info(c.ctx, "stats", "memory", "clients", "cpu").Result()
	if err != nil {
		return types.LiveMetricsData{}, err
	}

	data := types.LiveMetricsData{
		Timestamp: time.Now(),
	}

	for line := range strings.SplitSeq(info, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}

		key, value := parts[0], parts[1]
		switch key {
		case "instantaneous_ops_per_sec":
			data.OpsPerSec, _ = strconv.ParseFloat(value, 64)
		case "used_memory":
			data.UsedMemoryBytes, _ = strconv.ParseInt(value, 10, 64)
		case "connected_clients":
			data.ConnectedClients, _ = strconv.ParseInt(value, 10, 64)
		case "blocked_clients":
			data.BlockedClients, _ = strconv.ParseInt(value, 10, 64)
		case "keyspace_hits":
			data.KeyspaceHits, _ = strconv.ParseInt(value, 10, 64)
		case "keyspace_misses":
			data.KeyspaceMisses, _ = strconv.ParseInt(value, 10, 64)
		case "expired_keys":
			data.ExpiredKeys, _ = strconv.ParseInt(value, 10, 64)
		case "evicted_keys":
			data.EvictedKeys, _ = strconv.ParseInt(value, 10, 64)
		case "instantaneous_input_kbps":
			data.InputKbps, _ = strconv.ParseFloat(value, 64)
		case "instantaneous_output_kbps":
			data.OutputKbps, _ = strconv.ParseFloat(value, 64)
		case "used_cpu_sys":
			data.UsedCPUSys, _ = strconv.ParseFloat(value, 64)
		case "used_cpu_user":
			data.UsedCPUUser, _ = strconv.ParseFloat(value, 64)
		case "total_connections_received":
			data.TotalConnections, _ = strconv.ParseInt(value, 10, 64)
		case "rejected_connections":
			data.RejectedConns, _ = strconv.ParseInt(value, 10, 64)
		}
	}

	return data, nil
}
