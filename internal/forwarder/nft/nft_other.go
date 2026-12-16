//go:build !linux

package nft

import (
	"context"

	"portpanel/internal/forwarder"
	"portpanel/internal/model"
)

// Backend is unavailable outside Linux; this stub lets the project build
// (and the UI be developed) on other systems.
type Backend struct{}

// New returns the stub backend.
func New() *Backend { return &Backend{} }

func (b *Backend) Name() string                                 { return model.DefaultBackend }
func (b *Backend) Init(context.Context) error                   { return forwarder.ErrUnavailable }
func (b *Backend) Apply(context.Context, []model.Forward) error { return nil }
func (b *Backend) Counters() (map[int64]model.Traffic, error)   { return map[int64]model.Traffic{}, nil }
func (b *Backend) DropConnections(context.Context, int64) error { return nil }
func (b *Backend) Healthy(context.Context) error                { return nil }
func (b *Backend) Teardown(context.Context) error               { return nil }
func (b *Backend) Close() error                                 { return nil }
