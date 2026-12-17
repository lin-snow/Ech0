package mail

import (
	"bufio"
	"context"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/setting"
)

// TestSendSMTPAgainstLocalServer exercises the real client path — EHLO, envelope,
// DATA, and body construction — without a network dependency.
func TestSendSMTPAgainstLocalServer(t *testing.T) {
	server := newSMTPServer(t)
	host, portText, err := net.SplitHostPort(server.addr)
	if err != nil {
		t.Fatalf("split addr: %v", err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}
	cfg := setting.Mail{
		Enabled:    true,
		Host:       host,
		Port:       port,
		From:       "ech0@example.com",
		FromName:   "Ech0",
		TLS:        setting.MailTLSOpportunistic,
		TimeoutSec: 5,
	}
	err = sendSMTP(context.Background(), cfg, Message{
		To:      []Address{{Name: "Ada", Email: "ada@example.com"}},
		Subject: "Notification test",
		Text:    "hello from the transport test",
	})
	if err != nil {
		t.Fatalf("sendSMTP: %v", err)
	}
	body := server.message(t)
	for _, want := range []string{"Subject: Notification test", "hello from the transport test", "ada@example.com"} {
		if !strings.Contains(body, want) {
			t.Fatalf("message missing %q:\n%s", want, body)
		}
	}
}

type smtpServer struct {
	addr    string
	mu      sync.Mutex
	payload string
}

func newSMTPServer(t *testing.T) *smtpServer {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	server := &smtpServer{addr: listener.Addr().String()}
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		server.serve(bufio.NewReader(conn), conn)
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		<-done
	})
	return server
}

func (s *smtpServer) serve(reader *bufio.Reader, conn net.Conn) {
	write := func(line string) { _, _ = conn.Write([]byte(line + "\r\n")) }
	write("220 localhost ESMTP test")
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		command := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(command, "EHLO"), strings.HasPrefix(command, "HELO"):
			write("250-localhost")
			write("250 8BITMIME")
		case strings.HasPrefix(command, "MAIL FROM"), strings.HasPrefix(command, "RCPT TO"):
			write("250 OK")
		case command == "DATA":
			write("354 End data with <CR><LF>.<CR><LF>")
			var payload strings.Builder
			for {
				dataLine, err := reader.ReadString('\n')
				if err != nil {
					return
				}
				if dataLine == ".\r\n" {
					break
				}
				payload.WriteString(dataLine)
			}
			s.mu.Lock()
			s.payload = payload.String()
			s.mu.Unlock()
			write("250 OK")
		case command == "QUIT":
			write("221 Bye")
			return
		case command == "":
			return
		default:
			write("250 OK")
		}
	}
}

func (s *smtpServer) message(t *testing.T) string {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.payload == "" {
		t.Fatal("server received no message")
	}
	return s.payload
}
