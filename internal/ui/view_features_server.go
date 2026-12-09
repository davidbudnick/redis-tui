package ui

import (
	"fmt"
	"strings"
)

// viewClientList lists connected clients full screen.
func (m Model) viewClientList() string {
	w := m.listWidth()
	rows := make([]listRow, len(m.ClientList))
	for i, c := range m.ClientList {
		name := c.Name
		if name == "" {
			name = "-"
		}
		addr, n, age := cell(c.Addr, 24), cell(name, 20), truncateRunes(c.Age.String(), w-46)
		rows[i] = listRow{plain: addr + "  " + n + "  " + age, styled: normalStyle.Render(addr) + "  " + hashFieldStyle.Render(n) + "  " + dimStyle.Render(age)}
	}
	return m.listScreen(listView{
		title: "Connected Clients", info: fmt.Sprintf("%d clients", len(rows)), empty: "No clients connected.",
		header: fmt.Sprintf("%-24s  %-20s  %s", "Address", "Name", "Age"), rows: rows, sel: m.SelectedClientIdx,
		help: "j/k:nav  r:refresh  esc:back",
	})
}

func (m Model) viewMemoryStats() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("Memory Statistics"))
	b.WriteString("\n\n")

	if m.MemoryStats == nil {
		b.WriteString(dimStyle.Render("Loading memory stats..."))
	} else {
		stats := []struct {
			label string
			value string
		}{
			{"Used Memory", formatBytes(m.MemoryStats.UsedMemory)},
			{"Peak Memory", formatBytes(m.MemoryStats.PeakMemory)},
			{"Fragmentation Ratio", fmt.Sprintf("%.2f", m.MemoryStats.FragRatio)},
			{"RSS", m.MemoryStats.RSS},
			{"Lua Memory", m.MemoryStats.LuaMemory},
		}

		for _, stat := range stats {
			b.WriteString(keyStyle.Render(fmt.Sprintf("%-22s", stat.label+":")))
			b.WriteString(normalStyle.Render(stat.value))
			b.WriteString("\n")
		}

		if len(m.MemoryStats.TopKeys) > 0 {
			b.WriteString("\n")
			b.WriteString(keyStyle.Render("Top Keys by Memory:"))
			b.WriteString("\n")
			for _, key := range m.MemoryStats.TopKeys {
				fmt.Fprintf(&b, "  %s: %s\n", key.Key, formatBytes(key.Memory))
			}
		}
	}

	b.WriteString("\n")
	b.WriteString(helpStyle.Render("r:refresh  esc:back"))

	return m.renderModal(b.String())
}

// viewClusterInfo lists cluster nodes full screen.
func (m Model) viewClusterInfo() string {
	w := m.listWidth()
	rows := make([]listRow, len(m.ClusterNodes))
	for i, node := range m.ClusterNodes {
		slots := node.Slots
		if slots == "" {
			slots = "-"
		}
		id, addr, role, sl := cell(node.ID, 12), cell(node.Addr, 24), cell(node.Role, 8), truncateRunes(slots, w-50)
		rows[i] = listRow{plain: id + "  " + addr + "  " + role + "  " + sl, styled: idStyle.Render(id) + "  " + normalStyle.Render(addr) + "  " + keyStyle.Render(role) + "  " + dimStyle.Render(sl)}
	}
	empty := "No cluster nodes found."
	if !m.ClusterEnabled {
		empty, rows = "Cluster mode is not enabled on this Redis instance.", nil
	}
	return m.listScreen(listView{
		title: "Cluster Info", info: fmt.Sprintf("%d nodes", len(rows)), empty: empty,
		header: fmt.Sprintf("%-12s  %-24s  %-8s  %s", "Node", "Address", "Role", "Slots"), rows: rows, sel: m.SelectedNodeIdx,
		help: "j/k:nav  r:refresh  esc:back",
	})
}

// viewKeyspaceEvents shows the newest keyspace events full screen.
func (m Model) viewKeyspaceEvents() string {
	w := m.listWidth()
	rows := make([]listRow, len(m.KeyspaceEvents))
	for i, e := range m.KeyspaceEvents {
		at, ev, k := e.Timestamp.Format("15:04:05"), cell(e.Event, 12), truncateRunes(escapeControl(e.Key), w-24)
		rows[i] = listRow{plain: at + "  " + ev + "  " + k, styled: dimStyle.Render(at) + "  " + keyStyle.Render(ev) + "  " + normalStyle.Render(k)}
	}
	sub := dimStyle.Render("o Not subscribed")
	if m.KeyspaceSubActive {
		sub = successStyle.Render("* Listening for events...")
	}
	return m.listScreen(listView{
		title: "Keyspace Events", info: fmt.Sprintf("%d events", len(rows)), sub: sub, empty: "No events received yet.",
		header: fmt.Sprintf("%-8s  %-12s  %s", "Time", "Event", "Key"), rows: rows, tail: true,
		help: "c:clear  esc:back",
	})
}
