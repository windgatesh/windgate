package sshx

import (
	"slices"
	"testing"
	"time"
)

const sampleStats = `cpu  4705 356 584 3699176 23060 0 277 0 0 0
cpu0 1393 280 330 920231 5788 0 37 0 0 0
cpu1 1088 33 99 925806 5779 0 199 0 0 0
intr 1462898
MemTotal:        8040256 kB
MemFree:          912412 kB
MemAvailable:    6823316 kB
SwapTotal:       2097148 kB
SwapFree:        2097148 kB
9405.29 36741.75
0.10 0.05 0.01 1/245 8123
Inter-|   Receive                                                |  Transmit
 face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed
    lo:  123456     100    0    0    0     0          0         0   123456     100    0    0    0     0       0          0
  eth0: 98765432  65432    0    0    0     0          0         0 12345678   43210    0    0    0     0       0          0
docker0: 555 1 0 0 0 0 0 0 666 1 0 0 0 0 0 0
@@df
Filesystem     1024-blocks      Used Available Capacity Mounted on
/dev/sda1 102350568 10180316 92153868 10% /
/dev/sda1 102350568 10180316 92153868 10% /var/lib/bind
/dev/sdb1 1000000 100000 900000 10% /backup
/dev/sdc1 1000000 900000 100000 90% /srv/my data
/dev/sda1 102350568 10180316 92153868 10% /etc/hosts
@@io
   8       0 sda 100 0 2000 0 50 0 4000 0 0 0 0
   8       1 sda1 100 0 2000 0 50 0 4000 0 0 0 0
   7       0 loop0 100 0 2000 0 50 0 4000 0 0 0 0
 259       0 nvme0n1 10 0 1000 0 5 0 500 0 0 0 0
@@os
Linux 6.8.0-45-generic
web-01
PRETTY_NAME="Ubuntu 24.04.1 LTS"
`

func TestParseStats(t *testing.T) {
	raw, err := parseStats([]byte(sampleStats))

	if err != nil {
		t.Fatal(err)
	}

	if raw.stats.Cores != 2 || raw.stats.MemTotal != 8040256*1024 || raw.stats.Hostname != "web-01" || raw.stats.OS != "Ubuntu 24.04.1 LTS" {
		t.Fatalf("unexpected stats: %+v", raw.stats)
	}

	if raw.rx != 98765432 || raw.tx != 12345678 {
		t.Fatalf("unexpected network totals: rx %d tx %d", raw.rx, raw.tx)
	}
}

func TestParseStatsListsEveryDiskOnce(t *testing.T) {
	raw, err := parseStats([]byte(sampleStats))

	if err != nil {
		t.Fatal(err)
	}

	var got []string

	for _, disk := range raw.stats.Disks {
		got = append(got, disk.Mount)
	}

	if want := []string{"/", "/srv/my data", "/backup"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}

	if share := raw.stats.Disks[1].Share(); share != 0.9 {
		t.Fatalf("got %v used, want 0.9", share)
	}

	if raw.read != 3000*sectorSize || raw.wrote != 4500*sectorSize {
		t.Fatalf("got %d read and %d written, want only whole disks", raw.read, raw.wrote)
	}
}

func TestStatsSinceTheLastSample(t *testing.T) {
	start := time.Now()
	prev := &raw{at: start, cpu: ticks{100, 50}, rx: 10, tx: 10, read: 100, wrote: 100, hasIO: true}
	next := &raw{at: start.Add(2 * time.Second), cpu: ticks{200, 125}, rx: 30, tx: 5, read: 300, wrote: 500, hasIO: true}
	got := next.since(prev)

	if got.CPU != 0.25 {
		t.Fatalf("got CPU %v, want 0.25", got.CPU)
	}

	if got.ReadRate != 100 || got.WriteRate != 200 {
		t.Fatalf("got %v read and %v written a second, want 100 and 200", got.ReadRate, got.WriteRate)
	}

	if got.RxRate != -1 {
		t.Fatalf("got %v received a second after the counter went back, want none", got.RxRate)
	}
}

func TestParseStatsWithoutProc(t *testing.T) {
	if _, err := parseStats([]byte("@@df\n@@os\nDarwin 23.0\n")); err != ErrNoStats {
		t.Fatalf("got %v, want ErrNoStats", err)
	}
}

func FuzzParseStats(f *testing.F) {
	f.Add([]byte(sampleStats))
	f.Add([]byte("cpu\n@@os\n\n\n"))
	f.Add([]byte("cpu 1 2 3\n:x\n x: 1 2 3 4 5 6 7 8 9\n1.0 2.0\n"))

	f.Fuzz(func(t *testing.T, out []byte) {
		raw, err := parseStats(out)

		if err != nil {
			return
		}

		if raw.stats.MemUsed > raw.stats.MemTotal || raw.stats.SwapUsed > raw.stats.SwapTotal {
			t.Fatalf("used exceeds total: %+v", raw.stats)
		}

		if len([]rune(raw.stats.OS)) > maxStatsText || len([]rune(raw.stats.Kernel)) > maxStatsText || len([]rune(raw.stats.Hostname)) > maxStatsText {
			t.Fatal("text not clipped")
		}
	})
}
