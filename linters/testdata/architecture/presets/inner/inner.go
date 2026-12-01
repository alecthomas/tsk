package inner

import (
	"os" // want `must not import os`

	"example.com/presets/outer" // want `must not import \S+ outer`
)

var (
	_ = os.Getenv
	_ = outer.Name
)
