// Package mail hands plain-text messages to a mail relay.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/layer87-labs/nosquare/internal/server/config"
)

// Message is one mail to one person.
type Message struct{ To, Subject, Body string }

// Sender delivers mails.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// SMTP sends through a relay.
type SMTP struct{ Config config.SMTP }

// Send delivers a message or fails within 30 seconds.
func (s SMTP) Send(ctx context.Context, m Message) error {
	if strings.ContainsAny(m.To+m.Subject, "\r\n") {
		return errors.New("line break in a mail header")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	address := net.JoinHostPort(s.Config.Host, strconv.Itoa(s.Config.Port))
	secure := &tls.Config{ServerName: s.Config.Host, MinVersion: tls.VersionTLS12}
	var conn net.Conn
	var err error
	if s.Config.TLS == "tls" {
		conn, err = (&tls.Dialer{Config: secure}).DialContext(ctx, "tcp", address)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, s.Config.Host)
	if err != nil {
		return err
	}
	if s.Config.TLS == "starttls" { // fails when the relay does not offer it; there is no way back to plain text
		if err := client.StartTLS(secure); err != nil {
			return err
		}
	}
	if s.Config.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", s.Config.Username, s.Config.Password, s.Config.Host)); err != nil {
			return err
		}
	}
	if err := client.Mail(s.Config.From.Address); err != nil {
		return err
	}
	if err := client.Rcpt(m.To); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(s.compose(m, time.Now())); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	_ = client.Quit() // the relay has accepted the message already
	return nil
}

func (s SMTP) compose(m Message, now time.Time) []byte {
	var id [16]byte
	rand.Read(id[:])
	_, domain, _ := strings.Cut(s.Config.From.Address, "@")
	var out bytes.Buffer
	for _, header := range [][2]string{
		{"From", s.Config.From.String()}, {"To", m.To}, {"Subject", mime.QEncoding.Encode("utf-8", m.Subject)},
		{"Date", now.Format(time.RFC1123Z)}, {"Message-ID", "<" + hex.EncodeToString(id[:]) + "@" + domain + ">"},
		{"MIME-Version", "1.0"}, {"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "quoted-printable"}, {"Auto-Submitted", "auto-generated"},
	} {
		fmt.Fprintf(&out, "%s: %s\r\n", header[0], header[1])
	}
	out.WriteString("\r\n")
	body := quotedprintable.NewWriter(&out)
	_, _ = body.Write([]byte(m.Body)) // a buffer takes everything
	_ = body.Close()
	return out.Bytes()
}

// Permanent tells whether trying again is pointless.
func Permanent(err error) bool {
	var reply *textproto.Error
	return errors.As(err, &reply) && reply.Code >= 500
}

// Describe returns what may be logged about a failure. The text of a relay often repeats the address, so only its
// code is kept.
func Describe(err error) string {
	var reply *textproto.Error
	if errors.As(err, &reply) {
		return "relay answered " + strconv.Itoa(reply.Code)
	}
	var network net.Error
	if errors.As(err, &network) && network.Timeout() {
		return "relay did not answer in time"
	}
	return "relay is not reachable or refused the connection"
}
