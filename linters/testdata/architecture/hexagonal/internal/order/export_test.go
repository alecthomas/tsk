package order_test

import (
	"testing"

	"example.com/shop/internal/billing" // want `domain internal/order must not import domain internal/billing`
	"example.com/shop/internal/order"
)

func TestExternal(t *testing.T) {
	_ = billing.Invoice{}
	_ = order.Order{}
}
