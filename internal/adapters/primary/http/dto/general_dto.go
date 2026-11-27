package dto

type GeneralResponse[T any] struct {
	Data T `json:"data"`
}

type ErrorResponse struct {
	Message string `json:"message"`
}

type LivenessResponse struct {
	Status string `json:"status"`
}

type ReadinessResponse struct {
	Status string `json:"status"`
}
