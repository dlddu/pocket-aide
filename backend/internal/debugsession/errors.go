package debugsession

import "errors"

// What a caller or the app can get wrong, each with its own sentence so none of
// them arrives disguised as an empty session.
var (
	ErrNoRequester   = errors.New("requester is required")
	ErrUnknownAspect = errors.New("unknown aspect")
	ErrTTLRange      = errors.New("ttl out of range")
	ErrNotFound      = errors.New("no such debug session")
	ErrExpired       = errors.New("debug session expired")
)
