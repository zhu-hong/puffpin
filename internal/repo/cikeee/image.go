package cikeee

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"strings"
)

const (
	// maxImageBytes 限制单张配图大小，同时限制缓存中图片的体积。
	maxImageBytes = 2 << 20
	// maxImageDimension 限制图片宽高，避免异常图片占用过多内存。
	maxImageDimension = 10000
)

// validateImage 根据实际内容识别并校验安全图片格式，返回对应的 MIME 类型。
// 只接受 JPEG、PNG、GIF、WebP，拒绝 SVG、HTML 等可能携带脚本的内容。
func validateImage(data []byte) (string, error) {
	if len(data) == 0 {
		return "", errors.New("图片为空")
	}
	if len(data) > maxImageBytes {
		return "", fmt.Errorf("图片超过 %d 字节", maxImageBytes)
	}
	if isWebP(data) {
		return "image/webp", nil
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("无法识别的图片: %w", err)
	}
	var mime string
	switch format {
	case "jpeg":
		mime = "image/jpeg"
	case "png":
		mime = "image/png"
	case "gif":
		mime = "image/gif"
	default:
		return "", fmt.Errorf("不支持的图片格式: %s", format)
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > maxImageDimension || config.Height > maxImageDimension {
		return "", fmt.Errorf("图片尺寸异常: %dx%d", config.Width, config.Height)
	}
	return mime, nil
}

// isWebP 做基础容器校验：RIFF/WEBP 头、首个 chunk 大小和类型合法。
func isWebP(data []byte) bool {
	if len(data) < 20 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return false
	}
	riffSize := int(binary.LittleEndian.Uint32(data[4:8]))
	if riffSize < 4 || riffSize > len(data)-8 {
		return false
	}
	chunkSize := int(binary.LittleEndian.Uint32(data[16:20]))
	if chunkSize <= 0 || chunkSize > len(data)-20 {
		return false
	}
	payload := data[20 : 20+chunkSize]
	switch string(data[12:16]) {
	case "VP8X":
		return chunkSize >= 10
	case "VP8L":
		return chunkSize >= 5 && payload[0] == 0x2f
	case "VP8 ":
		return chunkSize >= 10 && payload[3] == 0x9d && payload[4] == 0x01 && payload[5] == 0x2a
	default:
		return false
	}
}

// encodeDataURL 将已校验的图片字节编码成 data URL。
func encodeDataURL(mime string, data []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// decodeDataURL 解析并校验缓存或来源传入的图片 data URL。
func decodeDataURL(raw string) (string, []byte, error) {
	rest, ok := strings.CutPrefix(raw, "data:")
	if !ok {
		return "", nil, errors.New("图片地址不是 data URL")
	}
	header, encoded, ok := strings.Cut(rest, ";base64,")
	if !ok {
		return "", nil, errors.New("图片 data URL 缺少 base64 编码")
	}
	if !isAllowedImageMIME(header) {
		return "", nil, fmt.Errorf("不支持的图片类型: %s", header)
	}
	if len(encoded) > base64.StdEncoding.EncodedLen(maxImageBytes) {
		return "", nil, fmt.Errorf("图片超过 %d 字节", maxImageBytes)
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", nil, fmt.Errorf("图片 base64 无效: %w", err)
	}
	if len(data) == 0 {
		return "", nil, errors.New("图片为空")
	}
	if len(data) > maxImageBytes {
		return "", nil, fmt.Errorf("图片超过 %d 字节", maxImageBytes)
	}
	actual, err := validateImage(data)
	if err != nil {
		return "", nil, err
	}
	if actual != header {
		return "", nil, fmt.Errorf("图片类型不匹配: 声明 %s，实际 %s", header, actual)
	}
	return header, data, nil
}

func isAllowedImageMIME(mime string) bool {
	switch mime {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return true
	default:
		return false
	}
}

func imageExt(mime string) string {
	switch mime {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	default:
		return ".img"
	}
}
