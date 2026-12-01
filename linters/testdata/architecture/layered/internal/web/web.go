package web

import (
	"net/http"

	"example.com/layered/internal/model"
	"example.com/layered/internal/service"
	"example.com/layered/internal/store"
)

var (
	_ http.Handler
	_ model.User
	_ service.Users
	_ store.DB
)
