package utils

import (
	"net/url"
	"strings"
	"testing"
)

func TestContentDispositionChineseFilename(t *testing.T) {
	filename := "要核对_20261126_235511.csv"
	header := contentDisposition(filename)
	if !strings.HasPrefix(header, `attachment; filename="`) {
		t.Fatalf("missing ASCII fallback: %s", header)
	}
	if strings.Contains(header, "要核对") {
		t.Fatalf("raw UTF-8 leaked into ASCII fallback: %s", header)
	}
	const marker = "filename*=UTF-8''"
	idx := strings.Index(header, marker)
	if idx < 0 {
		t.Fatalf("missing RFC 5987 filename: %s", header)
	}
	decoded, err := url.PathUnescape(header[idx+len(marker):])
	if err != nil {
		t.Fatalf("decode filename: %v", err)
	}
	if decoded != filename {
		t.Fatalf("decoded filename = %q, want %q", decoded, filename)
	}
}
