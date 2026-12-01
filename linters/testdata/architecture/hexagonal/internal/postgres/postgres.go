package postgres

import (
	"database/sql"

	"example.com/shop/internal/billing"
	"example.com/shop/internal/httpapi" // want `adapter internal/postgres must not import adapter internal/httpapi: adapters reach each other only through a domain`
	"example.com/shop/internal/kernel"
	"example.com/shop/internal/postgres/schema"
)

var (
	_ sql.DB
	_ billing.Invoice
	_ httpapi.Handler
	_ kernel.ID
	_ = schema.Version
)
