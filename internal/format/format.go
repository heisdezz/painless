// Package format provides human-readable formatting helpers for file sizes,
// media durations, paths, and MIME types across screens and services.
package format

import (
	"fmt"
	"strconv"
	"strings"
)

// Bytes formats a byte count using binary thresholds with KB/MB/GB labels and
// one decimal place (e.g. "512 B", "1.5 KB", "2.0 TB").
func Bytes(bytes uint64) string {
	return formatUnitBytes(bytes, "%.1f %s", []string{"KB", "MB", "GB", "TB", "PB", "EB"})
}

// BytesWhole formats a byte count using binary thresholds with whole-number
// rounding (e.g. "512 B", "2 KB", "932 GB").
func BytesWhole(bytes uint64) string {
	return formatUnitBytes(bytes, "%.0f %s", []string{"KB", "MB", "GB", "TB", "PB", "EB"})
}

// BytesIEC formats a byte count using IEC units (KiB, MiB, GiB, ...) with one
// decimal place.
func BytesIEC(bytes int64) string {
	if bytes < 0 {
		bytes = 0
	}
	return formatUnitBytes(uint64(bytes), "%.1f %s", []string{"KiB", "MiB", "GiB", "TiB", "PiB", "EiB"})
}

func formatUnitBytes(bytes uint64, pattern string, units []string) string {
	const unit = 1024
	if bytes < unit {
		return strconv.FormatUint(bytes, 10) + " B"
	}
	div, exp := uint64(unit), 0
	for n := bytes / unit; n >= unit && exp < len(units)-1; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf(pattern, float64(bytes)/float64(div), units[exp])
}

// Duration formats a whole-second media duration for compact tile badges
// (e.g. "0:42", "2:05").
func Duration(seconds int) string {
	if seconds < 0 {
		seconds = 0
	}
	if seconds < 60 {
		return fmt.Sprintf("0:%02d", seconds)
	}
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

// DurationMMSS formats seconds as zero-padded MM:SS (e.g. "00:42", "02:05").
func DurationMMSS(seconds float64) string {
	if seconds < 0 {
		seconds = 0
	}
	total := int(seconds)
	return fmt.Sprintf("%02d:%02d", total/60, total%60)
}

// BaseName extracts the file name from a relative path, treating both forward
// and backward slashes as separators.
func BaseName(path string) string {
	if slash := strings.LastIndexAny(path, `/\\`); slash >= 0 {
		return path[slash+1:]
	}
	return path
}

// MimeSubtype returns the subtype portion after '/' in a MIME type string
// (e.g. "image/jpeg" -> "jpeg").
func MimeSubtype(mimeType string) string {
	if slash := strings.IndexByte(mimeType, '/'); slash >= 0 && slash+1 < len(mimeType) {
		return mimeType[slash+1:]
	}
	return mimeType
}
