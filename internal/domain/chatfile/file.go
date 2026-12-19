// Package chatfile holds the rules for files shared in the chat room: ids,
// names, mime types and chunk boundary arithmetic. It does no IO.
package chatfile

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	// ChunkSize is the size of every uploaded chunk except the last one.
	ChunkSize int64 = 16 << 20
	// DefaultMime is used when the caller sends no mime type.
	DefaultMime = "application/octet-stream"

	maxNameRunes = 255
	maxMimeRunes = 100

	maxBlobDisplayNameBytes = 96
	maxBlobExtensionBytes   = 16
	blobInvalidChars        = `<>:"/\|?*`
)

// State is the lifecycle state of a file.
type State string

const (
	StateUploading State = "uploading"
	StateReady     State = "ready"
)

// File describes one file known to the file service. It never carries bytes.
type File struct {
	ID      string
	Name    string
	Mime    string
	Size    int64
	Hash    string
	State   State
	ModTime time.Time
}

func validLowerHex(value string, length int) bool {
	if len(value) != length {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// ValidID reports whether id is a 32-character lowercase hexadecimal id.
func ValidID(id string) bool {
	return validLowerHex(id, 32)
}

// ValidHash reports whether hash is a 64-character lowercase SHA-256 hex digest.
func ValidHash(hash string) bool {
	return validLowerHex(hash, 64)
}

// BlobDisplayName 把上传文件名变成适合拼在 hash 后面的磁盘名。
// 非法字符换成下划线，截断时保留扩展名；没有可用名字时返回空字符串。
func BlobDisplayName(raw string) string {
	name := strings.TrimSpace(raw)
	if name == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range name {
		if strings.ContainsRune(blobInvalidChars, r) || !unicode.IsPrint(r) {
			b.WriteByte('_')
			continue
		}
		b.WriteRune(r)
	}
	cleaned := strings.TrimRight(strings.TrimSpace(b.String()), " .")
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return ""
	}

	stem, ext := splitBlobExtension(cleaned)
	if ext != "" {
		stem = strings.TrimRight(
			truncateUTF8(stem, maxBlobDisplayNameBytes-len(ext)),
			" ",
		)
		if stem == "" {
			return ""
		}
		return stem + ext
	}
	stem = strings.TrimRight(
		truncateUTF8(cleaned, maxBlobDisplayNameBytes),
		" .",
	)
	if stem == "" {
		return ""
	}
	return stem
}

// splitBlobExtension 只在最后一段是短的 ASCII 字母数字时把扩展名分出来。
func splitBlobExtension(name string) (string, string) {
	dot := strings.LastIndexByte(name, '.')
	if dot <= 0 || dot == len(name)-1 || len(name)-dot-1 > maxBlobExtensionBytes {
		return name, ""
	}
	for i := dot + 1; i < len(name); i++ {
		c := name[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			return name, ""
		}
	}
	return name[:dot], name[dot:]
}

func truncateUTF8(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	cut := 0
	for i := range value {
		if i > limit {
			break
		}
		cut = i
	}
	return value[:cut]
}

// CleanName trims raw and validates the display name: 1-255 characters,
// without path separators, NUL or control characters.
func CleanName(raw string) (string, bool) {
	name := strings.TrimSpace(raw)
	if name == "" || utf8.RuneCountInString(name) > maxNameRunes {
		return "", false
	}
	for _, r := range name {
		if r == '/' || r == '\\' || r == 0 || unicode.IsControl(r) {
			return "", false
		}
	}
	return name, true
}

// CleanMime trims raw and validates the mime type. An empty value becomes
// DefaultMime.
func CleanMime(raw string) (string, bool) {
	mimeType := strings.TrimSpace(raw)
	if mimeType == "" {
		return DefaultMime, true
	}
	if utf8.RuneCountInString(mimeType) > maxMimeRunes {
		return "", false
	}
	for _, r := range mimeType {
		if r == 0 || unicode.IsControl(r) {
			return "", false
		}
	}
	return mimeType, true
}

// ChunkCount is the number of chunks needed to upload a file of size bytes.
func ChunkCount(size int64) int64 {
	if size <= 0 {
		return 0
	}
	return (size-1)/ChunkSize + 1
}

// ChunkLength returns the exact byte length of chunk index. The last chunk
// may be shorter than ChunkSize.
func ChunkLength(size, index int64) (int64, bool) {
	if size < 0 || index < 0 {
		return 0, false
	}
	if index >= ChunkCount(size) {
		return 0, false
	}
	remaining := size - index*ChunkSize
	if remaining < ChunkSize {
		return remaining, true
	}
	return ChunkSize, true
}
