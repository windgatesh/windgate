package sshx

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

const (
	rootMount  = "/"
	sectorSize = 512
	maxDisks   = 32
	blockSize  = 1024
)

var wholeDisk = regexp.MustCompile(`^(?:(?:sd|vd|xvd|hd)[a-z]+|nvme\d+n\d+|mmcblk\d+)$`)

type Disk struct {
	Mount             string
	Used, Free, Total uint64
	device            string
}

func (disk Disk) Share() float64 {
	if disk.Used+disk.Free == 0 {
		return 0
	}

	return float64(disk.Used) / float64(disk.Used+disk.Free)
}

func parseDisk(fields []string) (Disk, bool) {
	if len(fields) < 6 || !strings.HasPrefix(fields[5], rootMount) || strings.HasPrefix(fields[5], "/etc/") {
		return Disk{}, false
	}

	disk := Disk{
		device: fields[0],
		Total:  atou(fields[1]) * blockSize,
		Used:   atou(fields[2]) * blockSize,
		Free:   atou(fields[3]) * blockSize,
		Mount:  clip(strings.Join(fields[5:], " ")),
	}

	return disk, disk.Total > 0
}

func addDisk(disks []Disk, disk Disk) []Disk {
	index := slices.IndexFunc(disks, func(other Disk) bool { return other.device == disk.device })

	if index < 0 {
		return append(disks, disk)
	}

	if len(disk.Mount) < len(disks[index].Mount) {
		disks[index] = disk
	}

	return disks
}

func sortDisks(disks []Disk) []Disk {
	slices.SortStableFunc(disks, func(first, second Disk) int {
		switch {
		case first.Mount == rootMount:
			return -1
		case second.Mount == rootMount:
			return 1
		}

		return cmp.Compare(second.Share(), first.Share())
	})

	return disks[:min(len(disks), maxDisks)]
}
