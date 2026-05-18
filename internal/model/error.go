package model

type ErrorResponse struct {
	Message string `json:"message"`
}

type BadRequestDetail struct {
	Field   string `json:"field"`
	Message string `json:"message"`
	Type    string `json:"type"`
}

type BadRequestErrorResponse struct {
	Message string             `json:"message"`
	Details []BadRequestDetail `json:"details"`
}
