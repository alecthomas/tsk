package order

import (
	"context"
	"net/url"
	"os" // want `domain internal/order must not import os: declare an interface in the domain for what it needs, and inject the implementation from main`

	"net/http" // want `domain internal/order must not import net/http:`

	"example.com/shop/internal/billing" // want `domain internal/order must not import domain internal/billing:`
	"example.com/shop/internal/kernel"
	"example.com/shop/internal/order/pricing"
	"example.com/shop/internal/smtp" // want `domain internal/order must not import adapter internal/smtp:`
	"example.org/db"                 // want `domain internal/order must not import example.org/db:`
	"example.org/money"
)

type Order struct{}

var (
	_ = context.Background
	_ url.URL
	_ = os.Getenv
	_ = http.Get
	_ billing.Invoice
	_ kernel.ID
	_ = pricing.Total
	_ smtp.Sender
	_ db.Conn
	_ money.Amount
)
