package smtp

import (
	"net/smtp"

	"example.org/db"
)

type Sender struct{}

var (
	_ = smtp.SendMail
	_ db.Conn
)
