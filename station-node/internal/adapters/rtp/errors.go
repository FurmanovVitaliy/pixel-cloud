package rtp

import "github.com/FurmanovVitaliy/go-structured-errors/apperror"

// The pool's errors.
var (
	ErrInvalidConfig      = apperror.New("rtp", "RTP-001", "invalid listeners config")
	ErrConfigNotFound     = apperror.New("rtp", "RTP-002", "listeners config not found")
	ErrResourceLimit      = apperror.New("rtp", "RTP-004", "no free ports left")
	ErrResourceNotFound   = apperror.New("rtp", "RTP-006", "the group is not the pool's")
	ErrAllocationFailed   = apperror.New("rtp", "RTP-008", "taking ports failed")
	ErrInvalidAddressType = apperror.New("rtp", "RTP-011", "invalid address type")
)

// Log messages and fields of the pool.
const (
	msgAllocatorInitialized = "rtp pool loaded"
	msgResourceAllocated    = "took a group of ports"
	msgResourceReleased     = "gave back a group of ports"

	poolName = "rtp"

	fieldAllocatorType = "allocator_type"
	fieldPath          = "path"
	fieldError         = "error"
	fieldExpectedType  = "expected_type"
)
