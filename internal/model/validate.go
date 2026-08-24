package model

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
)

// traceIDPattern 约束 trace ID 形如 32 位十六进制（兼容 OpenTelemetry 风格）。
var traceIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{16,32}$`)

// spanIDPattern 约束 span ID 为 16 位十六进制。
var spanIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8,16}$`)

// ValidateTraceID 校验 trace ID 格式。
func ValidateTraceID(id string) error {
	if !traceIDPattern.MatchString(id) {
		return fmt.Errorf("%w: %q", ErrTraceIDInvalid, id)
	}
	return nil
}

// ValidateSpanID 校验 span ID 格式。
func ValidateSpanID(id string) error {
	if id != "" && !spanIDPattern.MatchString(id) {
		return fmt.Errorf("%w: %q", ErrTraceIDInvalid, id)
	}
	return nil
}

// HashContent 对片段原始内容计算 SHA-256，用于幂等去重与冲突检测。
func HashContent(service, operation, traceID, spanID, parent, content string, rawTS, skew int64) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%s|%s|%s|%d|%d",
		service, operation, traceID, spanID, parent, content, rawTS, skew)))
	return hex.EncodeToString(sum[:])
}

// BuildMessageKey 由 trace/span/重试信息构造消息关联键，用于去重与重试环检测。
func BuildMessageKey(traceID, spanID, operation string) string {
	return fmt.Sprintf("%s/%s/%s", traceID, spanID, operation)
}
