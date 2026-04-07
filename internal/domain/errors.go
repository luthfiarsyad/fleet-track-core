package domain

import "errors"

// Sentinel errors — returned by Repository, translated to HTTP codes by Transport.
var (
	ErrNotFound = errors.New("record not found")
)
