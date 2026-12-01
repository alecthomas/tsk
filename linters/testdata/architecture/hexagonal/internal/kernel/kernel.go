package kernel

import (
	"path/filepath" // want `shared internal/kernel must not import path/filepath: shared packages hold common types`

	"example.com/shop/internal/billing" // want `shared internal/kernel must not import domain internal/billing`
)

type ID string

var (
	_ = filepath.Join
	_ billing.Invoice
)
