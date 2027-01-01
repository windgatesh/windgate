package sshx

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	maxStatsOutput = 256 * 1024
	maxStatsText   = 128
)

const statsCommand = `cat /proc/stat /proc/meminfo /proc/uptime /proc/loadavg /proc/net/dev 2>/dev/null; echo '@@df'; awk '$2 == "/" || ($4 !~ "^ro(,|$)" && $1 ~ "^/dev/" && $1 !~ "^/dev/loop") || $3 == "zfs" {print $2}' /proc/mounts 2>/dev/null | xargs df -kP 2>/dev/null; echo '@@io'; cat /proc/diskstats 2>/dev/null; echo '@@os'; uname -sr; hostname; grep -m1 PRETTY_NAME /etc/os-release 2>/dev/null`

var virtualLinks = []string{"lo", "veth", "docker", "br-", "virbr"}

type Stats struct {
	CPU                  float64
	Cores                int
	MemUsed              uint64
	MemTotal             uint64
	Disks                []Disk
	Load1, Load5, Load15 float64
	SwapUsed, SwapTotal  uint64
	RxTotal, TxTotal     uint64
	OS, Kernel, Hostname string
	Uptime               time.Duration
	RxRate               float64
	TxRate               float64
	ReadRate             float64
	WriteRate            float64
}

var ErrNoStats = errors.New("stats: the server has no /proc")

type ticks struct {
	total, idle uint64
}

type raw struct {
	at          time.Time
	cpu         ticks
	rx, tx      uint64
	read, wrote uint64
	hasIO       bool
	stats       Stats
}

type Sampler struct {
	prev *raw
}

func (sampler *Sampler) Sample(client *Client) (Stats, error) {
	sess, err := client.NewSession()

	if err != nil {
		return Stats{}, err
	}

	defer sess.Close()
	stdout, err := sess.StdoutPipe()

	if err != nil {
		return Stats{}, err
	}

	if err := sess.Start(statsCommand); err != nil {
		return Stats{}, err
	}

	out, err := io.ReadAll(io.LimitReader(stdout, maxStatsOutput))

	if err != nil && len(out) == 0 {
		return Stats{}, err
	}

	raw, err := parseStats(out)

	if err != nil {
		return Stats{}, err
	}

	raw.at = time.Now()

	st := raw.since(sampler.prev)
	sampler.prev = raw
	return st, nil
}

func (sample *raw) since(prev *raw) Stats {
	stats := sample.stats
	stats.CPU, stats.RxRate, stats.TxRate, stats.ReadRate, stats.WriteRate = -1, -1, -1, -1, -1

	if prev == nil {
		return stats
	}

	stats.CPU = sample.cpu.busySince(prev.cpu)

	secs := sample.at.Sub(prev.at).Seconds()

	if secs <= 0 {
		return stats
	}

	if sample.rx >= prev.rx && sample.tx >= prev.tx {
		stats.RxRate = float64(sample.rx-prev.rx) / secs
		stats.TxRate = float64(sample.tx-prev.tx) / secs
	}

	if sample.hasIO && prev.hasIO && sample.read >= prev.read && sample.wrote >= prev.wrote {
		stats.ReadRate = float64(sample.read-prev.read) / secs
		stats.WriteRate = float64(sample.wrote-prev.wrote) / secs
	}

	return stats
}

func (now ticks) busySince(prev ticks) float64 {
	if now.total <= prev.total {
		return -1
	}

	if now.idle <= prev.idle {
		return 1
	}

	return max(1-float64(now.idle-prev.idle)/float64(now.total-prev.total), 0)
}

func parseTicks(fields []string) ticks {
	var sum ticks

	for index, value := range fields {
		count := atou(value)
		sum.total += count

		if index == 3 || index == 4 {
			sum.idle += count
		}
	}

	return sum
}

func isVirtual(link string) bool {
	return slices.ContainsFunc(virtualLinks, func(prefix string) bool {
		return link == prefix || prefix != "lo" && strings.HasPrefix(link, prefix)
	})
}

func parseStats(out []byte) (*raw, error) {
	sample := &raw{}
	var memAvail, swapFree uint64
	sawCPU := false
	section := ""
	osLine := 0

	sc := bufio.NewScanner(bytes.NewReader(out))

	for sc.Scan() {
		line := sc.Text()
		fields := strings.Fields(line)

		if len(fields) == 0 {
			continue
		}

		switch {
		case fields[0] == "@@df" || fields[0] == "@@io" || fields[0] == "@@os":
			section = fields[0]
		case section == "@@df":
			if disk, ok := parseDisk(fields); ok {
				sample.stats.Disks = addDisk(sample.stats.Disks, disk)
			}
		case section == "@@io":
			if len(fields) >= 10 && wholeDisk.MatchString(fields[2]) {
				sample.hasIO = true
				sample.read += atou(fields[5]) * sectorSize
				sample.wrote += atou(fields[9]) * sectorSize
			}
		case section == "@@os":
			switch {
			case strings.HasPrefix(line, "PRETTY_NAME="):
				sample.stats.OS = clip(strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), `"`))
			case osLine == 0:
				sample.stats.Kernel = clip(line)
			case osLine == 1:
				sample.stats.Hostname = clip(line)
			}

			osLine++
		case fields[0] == "cpu":
			sawCPU = true
			sample.cpu = parseTicks(fields[1:])
		case strings.HasPrefix(fields[0], "cpu"):
			sample.stats.Cores++
		case len(fields) >= 2 && fields[0] == "MemTotal:":
			sample.stats.MemTotal = atou(fields[1]) * 1024
		case len(fields) >= 2 && fields[0] == "MemAvailable:":
			memAvail = atou(fields[1]) * 1024
		case len(fields) >= 2 && fields[0] == "SwapTotal:":
			sample.stats.SwapTotal = atou(fields[1]) * 1024
		case len(fields) >= 2 && fields[0] == "SwapFree:":
			swapFree = atou(fields[1]) * 1024
		case len(fields) == 2 && isFloat(fields[0]) && isFloat(fields[1]):
			secs, _ := strconv.ParseFloat(fields[0], 64)
			sample.stats.Uptime = time.Duration(secs) * time.Second
		case len(fields) == 5 && strings.Contains(fields[3], "/"):
			sample.stats.Load1, _ = strconv.ParseFloat(fields[0], 64)
			sample.stats.Load5, _ = strconv.ParseFloat(fields[1], 64)
			sample.stats.Load15, _ = strconv.ParseFloat(fields[2], 64)
		case strings.Contains(fields[0], ":"):
			name, rest, _ := strings.Cut(line, ":")

			if name = strings.TrimSpace(name); name == "" || isVirtual(name) {
				continue
			}

			nf := strings.Fields(rest)

			if len(nf) >= 9 {
				sample.rx += atou(nf[0])
				sample.tx += atou(nf[8])
			}
		}
	}

	if !sawCPU {
		return nil, ErrNoStats
	}

	if sample.stats.MemTotal > memAvail {
		sample.stats.MemUsed = sample.stats.MemTotal - memAvail
	}

	if sample.stats.SwapTotal > swapFree {
		sample.stats.SwapUsed = sample.stats.SwapTotal - swapFree
	}

	sample.stats.Disks = sortDisks(sample.stats.Disks)
	sample.stats.RxTotal, sample.stats.TxTotal = sample.rx, sample.tx
	return sample, nil
}

func atou(text string) uint64 {
	number, _ := strconv.ParseUint(text, 10, 64)
	return number
}

func isFloat(text string) bool {
	_, err := strconv.ParseFloat(text, 64)
	return err == nil && strings.Contains(text, ".")
}

func clip(text string) string {
	if letters := []rune(text); len(letters) > maxStatsText {
		return string(letters[:maxStatsText])
	}

	return text
}
