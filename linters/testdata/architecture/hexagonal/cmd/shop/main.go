package main

import (
	"os"

	"example.com/shop/internal/httpapi"
	"example.com/shop/internal/order"
	"example.com/shop/internal/postgres/schema"
	"example.com/shop/internal/smtp"
)

func main() {
	_ = os.Args
	_ = httpapi.Handler{}
	_ = order.Order{}
	_ = schema.Version
	_ = smtp.Sender{}
}
