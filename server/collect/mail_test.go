package collect

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"
)

func TestMailPresets(t *testing.T) {
	cases := []struct {
		provider string
		host     string
		port     int
	}{
		{"qq", "smtp.qq.com", 465},
		{"163", "smtp.163.com", 465},
		{"gmail", "smtp.gmail.com", 465},
	}
	for _, tc := range cases {
		host, port, ok := mailPreset(tc.provider)
		if !ok || host != tc.host || port != tc.port {
			t.Fatalf("mailPreset(%q) = %q %d %v", tc.provider, host, port, ok)
		}
	}
	if _, _, ok := mailPreset("custom"); ok {
		t.Fatal("custom must not have a preset")
	}
}

func TestBuildMailMessageChineseAttachment(t *testing.T) {
	cfg := mailConfig{
		Provider:    "qq",
		FromAddress: "sender@example.com",
		FromName:    "搜集通",
		ToAddress:   "receiver@example.com",
		Host:        "smtp.qq.com",
		Port:        465,
		Password:    "secret",
	}
	attachment := bytes.Repeat([]byte("xlsx-binary-data-"), 512)
	message, err := buildMailMessage(cfg, "中文备份主题", "中文正文", "搜集记录.xlsx", attachment)
	if err != nil {
		t.Fatalf("build mail: %v", err)
	}
	for index, line := range bytes.Split(message, []byte("\r\n")) {
		if len(line) > 998 {
			t.Fatalf("mail line %d exceeds SMTP limit: %d octets", index, len(line))
		}
	}
	parsed, err := mail.ReadMessage(bytes.NewReader(message))
	if err != nil {
		t.Fatalf("parse mail: %v", err)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	if err != nil || subject != "中文备份主题" {
		t.Fatalf("subject = %q %v", subject, err)
	}
	mediaType, params, err := mime.ParseMediaType(parsed.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/mixed" {
		t.Fatalf("content type = %q %v", mediaType, err)
	}
	reader := multipart.NewReader(parsed.Body, params["boundary"])
	foundAttachment := false
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("read part: %v", err)
		}
		if strings.HasPrefix(part.Header.Get("Content-Disposition"), "attachment") {
			foundAttachment = true
			_, disposition, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
			if err != nil || disposition["filename"] != "搜集记录.xlsx" {
				t.Fatalf("attachment disposition = %v %v", disposition, err)
			}
			decoded, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, part))
			if err != nil || !bytes.Equal(decoded, attachment) {
				t.Fatalf("attachment payload = %q %v", decoded, err)
			}
		}
	}
	if !foundAttachment {
		t.Fatal("mail attachment missing")
	}
}

func TestBuildMailMessageZipContentType(t *testing.T) {
	cfg := mailConfig{FromAddress: "sender@example.com", ToAddress: "receiver@example.com"}
	message, err := buildMailMessage(cfg, "subject", "body", "backup.zip", []byte("zip-data"))
	if err != nil {
		t.Fatalf("build mail: %v", err)
	}
	parsed, err := mail.ReadMessage(bytes.NewReader(message))
	if err != nil {
		t.Fatalf("parse mail: %v", err)
	}
	mediaType, params, err := mime.ParseMediaType(parsed.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/mixed" {
		t.Fatalf("content type = %q %v", mediaType, err)
	}
	reader := multipart.NewReader(parsed.Body, params["boundary"])
	part, err := reader.NextPart()
	if err != nil {
		t.Fatalf("read text part: %v", err)
	}
	part, err = reader.NextPart()
	if err != nil {
		t.Fatalf("read attachment part: %v", err)
	}
	if got := part.Header.Get("Content-Type"); got != "application/zip" {
		t.Fatalf("attachment content type = %q", got)
	}
}

func TestSendMailContextTimesOutStalledSMTP(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		time.Sleep(200 * time.Millisecond)
	}()

	cfg := mailConfig{
		Provider: "qq", FromAddress: "sender@example.com", ToAddress: "receiver@example.com",
		Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Password: "secret",
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	started := time.Now()
	if err := sendMailContext(ctx, cfg, "subject", "body", "backup.xlsx", []byte("xlsx")); err == nil {
		t.Fatal("stalled SMTP should time out")
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("SMTP timeout took too long: %v", elapsed)
	}
}

func TestValidateSMTPHostRejectsInternalAddresses(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "10.0.0.8", "192.168.1.2", "::1", "169.254.1.1"} {
		if err := validateSMTPHost(host); err == nil {
			t.Errorf("validateSMTPHost(%q) should reject internal address", host)
		}
	}
	if err := validateSMTPHost("8.8.8.8"); err != nil {
		t.Fatalf("public IP should be accepted: %v", err)
	}
}

func TestMailAuthErrorQQHint(t *testing.T) {
	err := mailAuthError("qq", errors.New("invalid auth"))
	if err == nil || !strings.Contains(err.Error(), "授权码") {
		t.Fatalf("qq auth error = %v", err)
	}
}
