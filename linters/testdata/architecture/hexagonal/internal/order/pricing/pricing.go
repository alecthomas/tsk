package pricing

import "example.com/shop/internal/kernel"

func Total(id kernel.ID) int { return len(id) }
