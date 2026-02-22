package service

import "errors"

var (
	ErrNotFound          = errors.New("not found")
	ErrInvalidState      = errors.New("invalid state")
	ErrUnauthorized      = errors.New("unauthorized")
	ErrSwapNotPossible   = errors.New("swap not possible")
	ErrValidation        = errors.New("validation error")
)
