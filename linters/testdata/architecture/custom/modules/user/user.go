package user

import (
	"os"

	"example.com/custom/shared"
)

type User struct{}

var (
	_ = os.Getenv
	_ shared.ID
)
