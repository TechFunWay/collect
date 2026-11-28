package collect

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

type mailConfig struct {
	Provider    string
	FromAddress string
	FromName    string
	ToAddress   string
	Host        string
	Port        int
	Password    string
}

func mailPreset(provider string) (string, int, bool) {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "qq":
		return "smtp.qq.com", 465, true
	case "163":
		return "smtp.163.com", 465, true
	case "gmail":
		return "smtp.gmail.com", 465, true
	default:
		return "", 0, false
	}
}

func (s exportSettings) smtpConfig() mailConfig {
	return mailConfig{
		Provider:    s.MailProvider,
		FromAddress: s.MailFromAddress,
		FromName:    s.MailFromName,
		ToAddress:   s.MailToAddress,
		Host:        s.MailHost,
		Port:        s.MailPort,
		Password:    s.MailPassword,
	}
}

func (s exportSettings) mailConfigured() bool {
	return strings.TrimSpace(s.MailFromAddress) != "" &&
		strings.TrimSpace(s.MailToAddress) != "" &&
		strings.TrimSpace(s.MailHost) != "" &&
		s.MailPort > 0 &&
		strings.TrimSpace(s.MailPassword) != ""
}

type base64LineWriter struct {
	w   io.Writer
	col int
}

func (w *base64LineWriter) Write(p []byte) (int, error) {
	total := len(p)
	for len(p) > 0 {
		if w.col == 76 {
			if _, err := io.WriteString(w.w, "\r\n"); err != nil {
				return total - len(p), err
			}
			w.col = 0
		}
		chunk := 76 - w.col
		if chunk > len(p) {
			chunk = len(p)
		}
		n, err := w.w.Write(p[:chunk])
		w.col += n
		if err != nil {
			return total - len(p) + n, err
		}
		p = p[n:]
	}
	return total, nil
}

func writeBase64Part(w io.Writer, data []byte) error {
	encoder := base64.NewEncoder(base64.StdEncoding, &base64LineWriter{w: w})
	if _, err := encoder.Write(data); err != nil {
		return err
	}
	if err := encoder.Close(); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\r\n")
	return err
}

func buildMailMessage(cfg mailConfig, subject, body, filename string, attachment []byte) ([]byte, error) {
	if strings.TrimSpace(cfg.FromAddress) == "" || strings.TrimSpace(cfg.ToAddress) == "" {
		return nil, fmt.Errorf("发件人或收件邮箱为空")
	}
	from := (&mail.Address{Name: cfg.FromName, Address: cfg.FromAddress}).String()
	to := (&mail.Address{Address: cfg.ToAddress}).String()

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	boundary := writer.Boundary()

	fmt.Fprintf(&buf, "From: %s\r\n", from)
	fmt.Fprintf(&buf, "To: %s\r\n", to)
	fmt.Fprintf(&buf, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", subject))
	fmt.Fprintf(&buf, "MIME-Version: 1.0\r\n")
	fmt.Fprintf(&buf, "Content-Type: multipart/mixed; boundary=%s\r\n\r\n", boundary)

	textHeader := textproto.MIMEHeader{}
	textHeader.Set("Content-Type", "text/plain; charset=UTF-8")
	textHeader.Set("Content-Transfer-Encoding", "base64")
	textPart, err := writer.CreatePart(textHeader)
	if err != nil {
		return nil, err
	}
	if err := writeBase64Part(textPart, []byte(body)); err != nil {
		return nil, err
	}

	if filename != "" || len(attachment) > 0 {
		attachmentHeader := textproto.MIMEHeader{}
		contentType := "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
		if strings.HasSuffix(strings.ToLower(filename), ".zip") {
			contentType = "application/zip"
		}
		attachmentHeader.Set("Content-Type", contentType)
		attachmentHeader.Set("Content-Transfer-Encoding", "base64")
		attachmentHeader.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
		attachmentPart, err := writer.CreatePart(attachmentHeader)
		if err != nil {
			return nil, err
		}
		if err := writeBase64Part(attachmentPart, attachment); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

const smtpOperationTimeout = 30 * time.Second

func sendMail(cfg mailConfig, subject, body, filename string, attachment []byte) error {
	return sendMailContext(context.Background(), cfg, subject, body, filename, attachment)
}

func sendMailContext(ctx context.Context, cfg mailConfig, subject, body, filename string, attachment []byte) error {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, smtpOperationTimeout)
	defer cancel()

	if strings.TrimSpace(cfg.Host) == "" || cfg.Port <= 0 {
		return fmt.Errorf("SMTP 服务器配置不完整")
	}
	if strings.EqualFold(strings.TrimSpace(cfg.Provider), "custom") {
		if err := validateSMTPHost(cfg.Host); err != nil {
			return err
		}
	}
	message, err := buildMailMessage(cfg, subject, body, filename, attachment)
	if err != nil {
		return err
	}

	address := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	dialer := &net.Dialer{}
	var conn net.Conn
	if cfg.Port == 465 {
		raw, dialErr := dialer.DialContext(ctx, "tcp", address)
		if dialErr != nil {
			return dialErr
		}
		tlsConn := tls.Client(raw, &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12})
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			raw.Close()
			return err
		}
		conn = tlsConn
	} else {
		raw, dialErr := dialer.DialContext(ctx, "tcp", address)
		if dialErr != nil {
			return dialErr
		}
		conn = raw
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()
	defer close(done)

	client, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		return err
	}
	defer client.Close()
	if cfg.Port != 465 {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}); err != nil {
				return err
			}
		} else if cfg.Port == 587 {
			return fmt.Errorf("SMTP 服务器不支持 STARTTLS")
		}
	}

	if err := client.Auth(smtp.PlainAuth("", cfg.FromAddress, cfg.Password, cfg.Host)); err != nil {
		return mailAuthError(cfg.Provider, err)
	}
	if err := client.Mail(cfg.FromAddress); err != nil {
		return err
	}
	if err := client.Rcpt(cfg.ToAddress); err != nil {
		return err
	}
	data, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := data.Write(message); err != nil {
		_ = data.Close()
		return err
	}
	return data.Close()
}

func validateSMTPHost(host string) error {
	host = strings.TrimSpace(host)
	if host == "" || strings.ContainsAny(host, "/\\ \t\r\n") {
		return fmt.Errorf("自定义 SMTP 主机格式不正确")
	}
	if ip := net.ParseIP(host); ip != nil {
		if !isPublicSMTPIP(ip) {
			return fmt.Errorf("自定义 SMTP 主机必须解析到公网地址")
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return fmt.Errorf("无法解析 SMTP 主机: %w", err)
	}
	if len(addrs) == 0 {
		return fmt.Errorf("无法解析 SMTP 主机")
	}
	for _, addr := range addrs {
		if !isPublicSMTPIP(addr.IP) {
			return fmt.Errorf("自定义 SMTP 主机必须解析到公网地址")
		}
	}
	return nil
}

func isPublicSMTPIP(ip net.IP) bool {
	return ip != nil && ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() &&
		!ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast() && !ip.IsUnspecified() && !ip.IsMulticast()
}

func mailAuthError(provider string, err error) error {
	if strings.EqualFold(strings.TrimSpace(provider), "qq") {
		return fmt.Errorf("QQ 邮箱认证失败，请确认已开启 SMTP 并使用授权码（不是登录密码）: %w", err)
	}
	return fmt.Errorf("SMTP 认证失败: %w", err)
}
