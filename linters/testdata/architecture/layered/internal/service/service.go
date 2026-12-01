package service

import (
	"example.com/layered/internal/model"
	"example.com/layered/internal/util"
)

type Users struct{}

var (
	_ model.User
	_ = util.Trim
)
