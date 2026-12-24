//go:build windows

package process

import (
	"slices"
	"strings"

	"golang.org/x/sys/windows"
)

func environmentBlock(
	entries []string,
) ([]uint16, error) {
	sorted := slices.SortedStableFunc(slices.Values(entries), byName)
	block := make([]uint16, 0, len(sorted))
	for _, entry := range sorted {
		written, err := windows.UTF16FromString(entry)
		if err != nil {
			return nil, err
		}
		block = append(block, written...)
	}
	if len(block) == 0 {
		block = append(block, 0)
	}
	return append(block, 0), nil
}

func byName(
	a string,
	b string,
) int {
	return strings.Compare(nameIn(a), nameIn(b))
}

func nameIn(
	entry string,
) string {
	const drive = 1
	start := min(drive, len(entry))
	name, _, _ := strings.Cut(entry[start:], "=")
	return strings.ToUpper(entry[:start] + name)
}
