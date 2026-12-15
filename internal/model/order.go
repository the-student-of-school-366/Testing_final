package model

// AppVersion is the release under test.
const AppVersion = "1.0.0"

// Order is one shop order. JSON names match the course contract.
type Order struct {
	ID       string `json:"id"`
	Owner    string `json:"owner"`
	Title    string `json:"title"`
	Quantity int    `json:"quantity"`
	TotalRub int    `json:"totalRub"`
	Status   string `json:"status"`
}

// ErrorBody is the JSON shape of an API error.
type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
