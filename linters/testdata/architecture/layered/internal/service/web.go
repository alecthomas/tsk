package service

import "example.com/layered/internal/web/form" // want `application internal/service must not import presentation internal/web: a layer imports only the layers beneath it`

var _ form.Field
