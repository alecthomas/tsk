package shared

import (
	"os" // want `shared shared must not import os: shared packages depend on no module`
	"strings"
)

type ID string

var (
	_ = os.Getenv
	_ = strings.TrimSpace
)
