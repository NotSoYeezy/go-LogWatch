package metrics

import (
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/load"
	"github.com/shirou/gopsutil/v3/mem"
	netstat "github.com/shirou/gopsutil/v3/net"
	"github.com/shirou/gopsutil/v3/process"
)

// Metric is a single named float64 data point with optional tags.
type Metric struct {
	Name  string            `json:"name"`
	Value float64           `json:"value"`
	Tags  map[string]string `json:"tags,omitempty"`
}

// Collect gathers all system metrics and returns them as a slice.
func Collect() []Metric {
	var metrics []Metric

	// ── CPU ───────────────────────────────────────────────────────────────────
	if percents, err := cpu.Percent(0, false); err == nil && len(percents) > 0 {
		metrics = append(metrics, Metric{Name: "cpu.usage_percent", Value: percents[0]})
	}
	if perCore, err := cpu.Percent(0, true); err == nil {
		for i, p := range perCore {
			metrics = append(metrics, Metric{
				Name:  "cpu.core_usage_percent",
				Value: p,
				Tags:  map[string]string{"core": itoa(i)},
			})
		}
	}

	// ── Memory ────────────────────────────────────────────────────────────────
	if v, err := mem.VirtualMemory(); err == nil {
		metrics = append(metrics,
			Metric{Name: "mem.total_bytes", Value: float64(v.Total)},
			Metric{Name: "mem.used_bytes", Value: float64(v.Used)},
			Metric{Name: "mem.free_bytes", Value: float64(v.Free)},
			Metric{Name: "mem.usage_percent", Value: v.UsedPercent},
			Metric{Name: "mem.cached_bytes", Value: float64(v.Cached)},
			Metric{Name: "mem.buffers_bytes", Value: float64(v.Buffers)},
		)
	}
	if s, err := mem.SwapMemory(); err == nil {
		metrics = append(metrics,
			Metric{Name: "mem.swap_total_bytes", Value: float64(s.Total)},
			Metric{Name: "mem.swap_used_bytes", Value: float64(s.Used)},
			Metric{Name: "mem.swap_usage_percent", Value: s.UsedPercent},
		)
	}

	// ── Disk (per partition) ──────────────────────────────────────────────────
	if parts, err := disk.Partitions(false); err == nil {
		for _, part := range parts {
			if usage, err := disk.Usage(part.Mountpoint); err == nil {
				tags := map[string]string{"mount": part.Mountpoint, "device": part.Device}
				metrics = append(metrics,
					Metric{Name: "disk.usage_percent", Value: usage.UsedPercent, Tags: tags},
					Metric{Name: "disk.used_bytes", Value: float64(usage.Used), Tags: tags},
					Metric{Name: "disk.free_bytes", Value: float64(usage.Free), Tags: tags},
					Metric{Name: "disk.total_bytes", Value: float64(usage.Total), Tags: tags},
				)
			}
		}
	}

	// Disk I/O counters
	if ioMap, err := disk.IOCounters(); err == nil {
		for dev, io := range ioMap {
			tags := map[string]string{"device": dev}
			metrics = append(metrics,
				Metric{Name: "disk.read_bytes", Value: float64(io.ReadBytes), Tags: tags},
				Metric{Name: "disk.write_bytes", Value: float64(io.WriteBytes), Tags: tags},
				Metric{Name: "disk.read_count", Value: float64(io.ReadCount), Tags: tags},
				Metric{Name: "disk.write_count", Value: float64(io.WriteCount), Tags: tags},
			)
		}
	}

	// ── Network ───────────────────────────────────────────────────────────────
	if ifaces, err := netstat.IOCounters(true); err == nil {
		for _, iface := range ifaces {
			if iface.Name == "lo" || iface.Name == "Loopback Pseudo-Interface 1" {
				continue
			}
			tags := map[string]string{"interface": iface.Name}
			metrics = append(metrics,
				Metric{Name: "net.bytes_sent", Value: float64(iface.BytesSent), Tags: tags},
				Metric{Name: "net.bytes_recv", Value: float64(iface.BytesRecv), Tags: tags},
				Metric{Name: "net.packets_sent", Value: float64(iface.PacketsSent), Tags: tags},
				Metric{Name: "net.packets_recv", Value: float64(iface.PacketsRecv), Tags: tags},
				Metric{Name: "net.errin", Value: float64(iface.Errin), Tags: tags},
				Metric{Name: "net.errout", Value: float64(iface.Errout), Tags: tags},
				Metric{Name: "net.dropin", Value: float64(iface.Dropin), Tags: tags},
				Metric{Name: "net.dropout", Value: float64(iface.Dropout), Tags: tags},
			)
		}
	}

	// ── Load Average ─────────────────────────────────────────────────────────
	if avg, err := load.Avg(); err == nil {
		metrics = append(metrics,
			Metric{Name: "load.1m", Value: avg.Load1},
			Metric{Name: "load.5m", Value: avg.Load5},
			Metric{Name: "load.15m", Value: avg.Load15},
		)
	}

	// ── Processes ─────────────────────────────────────────────────────────────
	if procs, err := process.Processes(); err == nil {
		metrics = append(metrics, Metric{Name: "process.count", Value: float64(len(procs))})

		// Count zombies
		zombies := 0
		for _, p := range procs {
			if status, err := p.Status(); err == nil {
				for _, s := range status {
					if s == "Z" {
						zombies++
					}
				}
			}
		}
		metrics = append(metrics, Metric{Name: "process.zombie_count", Value: float64(zombies)})
	}

	return metrics
}

// CollectLoop calls Collect on the given interval and sends batches to the output channel.
func CollectLoop(interval time.Duration, out chan<- []Metric, done <-chan struct{}) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			out <- Collect()
		}
	}
}

func itoa(i int) string {
	return string(rune('0' + i))
}
