package audit

import "example.com/layered/internal/service" // want `infrastructure internal/store must not import application internal/service`

var _ service.Users
