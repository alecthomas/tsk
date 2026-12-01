package cart

import (
	"example.com/custom/modules/cart/api"
	"example.com/custom/modules/user" // want `module modules/cart must not import module modules/user: modules reach each other through interfaces`
)

const Order = "order"

var (
	_ api.Request
	_ user.User
)
