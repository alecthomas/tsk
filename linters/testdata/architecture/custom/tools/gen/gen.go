package gen

import (
	"encoding/json"
	"fmt" // want `tool tools/gen must not import fmt$`

	"example.com/custom/shared" // want `tool tools/gen must not import shared shared$`
)

const Name = "gen"

var (
	_ = json.Marshal
	_ = fmt.Sprint
	_ shared.ID
)
