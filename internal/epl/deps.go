package epl

import (
	"fmt"
	"time"
)

// parseDependencies decodes 易模块记录段.
func parseDependencies(r *reader) ([]ECDependency, error) {
	count := r.i32()
	if count < 0 {
		r.fail("negative dependency count %d", count)
	}
	deps := make([]ECDependency, 0, count)
	for i := int32(0); i < count; i++ {
		d := ECDependency{}
		d.InfoVersion = mustI32(r)
		if d.InfoVersion > 2 {
			r.fail("unsupported dependency info version %d", d.InfoVersion)
		}
		d.FileSize = r.i32()
		fileTime := r.i64()
		d.FileModified = fileTimeToTime(fileTime)
		if d.InfoVersion >= 2 {
			d.ReExport = r.i32() != 0
		}
		d.Name = r.stringWithLengthPrefix()
		d.Path = r.stringWithLengthPrefix()
		starts := r.int32sWithByteSizePrefix()
		counts := r.int32sWithByteSizePrefix()
		if len(starts) != len(counts) {
			r.fail("dependency id ranges mismatch: %d starts, %d counts", len(starts), len(counts))
		}
		for j := range starts {
			d.DefinedIds = append(d.DefinedIds, IDRange{Start: int(starts[j]), Count: int(counts[j])})
		}
		deps = append(deps, d)
	}
	return deps, nil
}

// fileTimeToTime converts a Windows FILETIME (100ns ticks since 1601-01-01 UTC)
// to time.Time.
func fileTimeToTime(ft int64) time.Time {
	const ticksToUnixEpoch = 116444736000000000
	unixNano := (ft - ticksToUnixEpoch) * 100
	return time.Unix(0, unixNano).UTC()
}

// dependencySummary is a convenience string for the UI.
func (d ECDependency) Summary() string {
	return fmt.Sprintf("%s (%s)", d.Name, d.Path)
}
