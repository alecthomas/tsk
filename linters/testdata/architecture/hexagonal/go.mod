module example.com/shop

go 1.27

require (
	example.org/db v0.0.0
	example.org/money v0.0.0
)

replace (
	example.org/db => ./third/db
	example.org/money => ./third/money
)
