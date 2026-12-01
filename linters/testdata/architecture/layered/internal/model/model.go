package model

import (
	"os"

	"example.com/layered/internal/store"
)

type User struct{}

var (
	_ = os.Getenv
	_ store.DB
)
