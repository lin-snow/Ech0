package service

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/setting"
)

// CommentMailer delivers administrator notifications for comment activity.
// Delivery is best effort: a broken SMTP server must never fail a comment.
type CommentMailer interface {
	Send(ctx context.Context, cfg setting.Comment, to, subject, body string) error
}

// NewCommentMailer returns the SMTP implementation used by the app.
func NewCommentMailer() CommentMailer { return smtpCommentMailer{} }

type smtpCommentMailer struct{}

func (smtpCommentMailer) Send(ctx context.Context, cfg setting.Comment, to, subject, body string) error {
	host := strings.TrimSpace(cfg.SMTPHost)
	from := strings.TrimSpace(cfg.SMTPFrom)
	if host == "" || to == "" {
		return errors.New("comment mail: host and recipient are required")
	}
	if from == "" {
		from = strings.TrimSpace(cfg.SMTPUsername)
	}
	fromAddr, err := mail.ParseAddress(from)
	if err != nil {
		return fmt.Errorf("comment mail: invalid sender: %w", err)
	}
	toAddr, err := mail.ParseAddress(to)
	if err != nil {
		return fmt.Errorf("comment mail: invalid recipient: %w", err)
	}
	port := cfg.SMTPPort
	if port == 0 {
		port = 587
	}
	address := net.JoinHostPort(host, strconv.Itoa(port))
	tlsConfig := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}

	dialer := &net.Dialer{Timeout: 10 * time.Second}
	var conn net.Conn
	if port == 465 {
		tlsDialer := &tls.Dialer{NetDialer: dialer, Config: tlsConfig}
		conn, err = tlsDialer.DialContext(ctx, "tcp", address)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return fmt.Errorf("comment mail: dial: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	}

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return fmt.Errorf("comment mail: greeting: %w", err)
	}
	defer func() { _ = client.Close() }()

	if port != 465 {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsConfig); err != nil {
				return fmt.Errorf("comment mail: starttls: %w", err)
			}
		} else if cfg.SMTPTLS {
			return errors.New("comment mail: server does not support STARTTLS")
		}
	}
	if username := strings.TrimSpace(cfg.SMTPUsername); username != "" {
		auth := smtp.PlainAuth("", username, cfg.SMTPPassword, host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("comment mail: auth: %w", err)
		}
	}
	if err := client.Mail(fromAddr.Address); err != nil {
		return fmt.Errorf("comment mail: sender: %w", err)
	}
	if err := client.Rcpt(toAddr.Address); err != nil {
		return fmt.Errorf("comment mail: recipient: %w", err)
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("comment mail: data: %w", err)
	}
	defer func() { _ = writer.Close() }()

	header := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nDate: %s\r\n\r\n",
		fromAddr.String(),
		toAddr.String(),
		mime.QEncoding.Encode("UTF-8", headerSafe(subject)),
		time.Now().Format(time.RFC1123Z),
	)
	if _, err := io.WriteString(writer, header+body); err != nil {
		return fmt.Errorf("comment mail: write: %w", err)
	}
	return nil
}

func headerSafe(value string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(value)
}
