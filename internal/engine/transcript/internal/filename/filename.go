package recording

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

const (
	maxFilenameLen = 128
	digestLen      = 32
	plainBytes     = "abcdefghijklmnopqrstuvwxyz0123456789._-@"
)

func Filename(
	name string,
) string {
	var b strings.Builder
	for i := range len(name) {
		b.WriteString(escapeByte(name[i]))
	}

	escaped := b.String()
	if strings.Trim(escaped, ".") == "" {
		escaped = "%" + escaped
	}
	if len(escaped) <= maxFilenameLen {
		return escaped
	}

	sum := sha256.Sum256([]byte(name))
	return escaped[:maxFilenameLen-digestLen-1] + "~" + hex.EncodeToString(sum[:])[:digestLen]
}

func escapeByte(
	c byte,
) string {
	if strings.IndexByte(plainBytes, c) >= 0 {
		return string(c)
	}
	return fmt.Sprintf("%%%02X", c)
}
