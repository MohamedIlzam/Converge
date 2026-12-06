package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"time"

	"github.com/MohamedIlzam/Converge/internal/app"
)

func smtpMailer(secureCookies bool) (app.VerificationMailer, error) {
	address := os.Getenv("SMTP_ADDR")
	if address == "" {
		return nil, nil
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("SMTP_ADDR must contain a host and port")
	}
	rawFrom := os.Getenv("SMTP_FROM")
	from, err := mail.ParseAddress(rawFrom)
	if err != nil || from.Address != rawFrom {
		return nil, fmt.Errorf("SMTP_FROM must be a bare email address")
	}
	username, password := os.Getenv("SMTP_USERNAME"), os.Getenv("SMTP_PASSWORD")
	if (username == "") != (password == "") {
		return nil, fmt.Errorf("set both SMTP_USERNAME and SMTP_PASSWORD for SMTP authentication")
	}
	allowInsecure := os.Getenv("SMTP_ALLOW_INSECURE") == "true"
	if allowInsecure && (secureCookies || username != "") {
		return nil, fmt.Errorf("plaintext SMTP is only supported with local HTTP and no SMTP authentication")
	}

	return func(ctx context.Context, recipient, link string) error {
		ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		err := sendVerificationMail(ctx, address, host, from.Address, recipient, link, username, password, allowInsecure)
		if err != nil {
			slog.Warn("verification email delivery failed")
		}
		return err
	}, nil
}

func sendVerificationMail(ctx context.Context, address, host, from, recipient, link, username, password string, allowInsecure bool) error {
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if supported, _ := client.Extension("STARTTLS"); supported {
		if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	} else if !allowInsecure {
		return fmt.Errorf("SMTP relay does not offer STARTTLS")
	}
	if username != "" {
		if err := client.Auth(smtp.PlainAuth("", username, password, host)); err != nil {
			return err
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	if err := client.Rcpt(recipient); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	message := "From: " + from + "\r\nTo: " + recipient + "\r\nSubject: Verify your Converge email\r\n" +
		"MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n" +
		"Open this link in a browser where you are signed in to Converge. It expires in 30 minutes.\r\n\r\n" +
		link + "\r\n\r\nIf you did not request this link, you can ignore this email.\r\n"
	if _, err := writer.Write([]byte(message)); err != nil {
		return err
	}
	return writer.Close()
}
