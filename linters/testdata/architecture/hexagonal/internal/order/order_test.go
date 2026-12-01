package order

import (
	"os"
	"testing"

	"example.com/shop/internal/smtp" // want `domain internal/order must not import adapter internal/smtp`
	"example.org/db"
)

func TestOrder(t *testing.T) {
	_ = os.Getenv
	_ = smtp.Sender{}
	_ = db.Conn{}
}
