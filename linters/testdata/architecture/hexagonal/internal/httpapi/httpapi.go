package httpapi

import (
	"net/http"

	"example.com/shop/internal/order"
)

type Handler struct{}

var (
	_ http.Handler
	_ = order.Order{}
)
