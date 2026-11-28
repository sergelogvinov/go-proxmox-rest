/*
Copyright 2026 Proxmox Community.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package storage provides access to the Proxmox VE storage API
// (endpoints under /storage).
package storage

import (
	"context"
	"fmt"
)

// Getter is the subset of the root client used by this package. It is
// satisfied by *proxmox.Client, which keeps the storage package decoupled
// from the root package (no import cycle).
type Getter interface {
	Get(ctx context.Context, path string, out any, params map[string]string) error
	Create(ctx context.Context, path string, out any, params map[string]string) error
	Update(ctx context.Context, path string, out any, params map[string]string) error
	Delete(ctx context.Context, path string, out any, params map[string]string) error
}

// Client provides access to the storage API section.
type Client struct {
	client Getter
}

// New returns a new storage client backed by the given root client.
func New(c Getter) *Client {
	return &Client{client: c}
}

// ListFilter filters the storages returned by GET /storage. Type is sent to
// the API as the "type" query parameter; every other field is applied
// client-side after the response is decoded, since Proxmox has no
// server-side support for them.
type ListFilter struct {
	// Type restricts the result to a single plugin type, e.g. "dir",
	// "zfs", "nfs". Empty fetches every type.
	Type string

	// StorageID restricts the result to a specific storage ID. Empty
	// disables the filter.
	StorageID string

	// Shared, when non-nil, keeps only storages whose Shared flag equals
	// *Shared. Nil disables the filter.
	Shared *bool

	// Match, when set, is evaluated last for each storage that passed the
	// filters above; the storage is kept only if Match returns true. Use it
	// for conditions List can't express directly, such as a check that
	// requires another API call. An error return aborts List, and that
	// error is returned to the caller.
	Match func(*Storage) (bool, error)
}

// List retrieves storages via GET /storage and applies filter to the
// decoded results. A zero ListFilter returns every storage.
//
// Proxmox filters the result and returns only storages for which the caller
// has either privilege on the storage-specific ACL path.
//
// +proxmox:rbac:path=/storage/{storage},method=GET,privs=Datastore.Audit;Datastore.AllocateSpace,match=any
func (c *Client) List(ctx context.Context, filter ListFilter) ([]Storage, error) {
	var params map[string]string
	if filter.Type != "" {
		params = map[string]string{"type": filter.Type}
	}

	var storages []Storage
	if err := c.client.Get(ctx, "/storage", &storages, params); err != nil {
		return nil, err
	}

	out := make([]Storage, 0, len(storages))

	for i := range storages {
		s := &storages[i]

		if filter.StorageID != "" && s.ID != filter.StorageID {
			continue
		}

		if filter.Shared != nil && s.Shared != *filter.Shared {
			continue
		}

		if filter.Match != nil {
			ok, err := filter.Match(s)
			if err != nil {
				return nil, err
			}

			if !ok {
				continue
			}
		}

		out = append(out, *s)
	}

	return out, nil
}

// Get retrieves a single storage configuration via GET /storage/{storage}.
//
// +proxmox:rbac:path=/storage/{storage},method=GET,privs=Datastore.Allocate,match=all
func (c *Client) Get(ctx context.Context, storageID string) (*Storage, error) {
	var storage Storage
	if err := c.client.Get(ctx, "/storage/"+storageID, &storage, nil); err != nil {
		return nil, err
	}

	return &storage, nil
}

// Create creates a new storage via POST /storage.
//
// +proxmox:rbac:path=/storage,method=POST,privs=Datastore.Allocate,match=all
func (c *Client) Create(ctx context.Context, opts *Storage) (*Storage, error) {
	if opts == nil {
		return nil, fmt.Errorf("storage: options are required")
	}
	if opts.ID == "" {
		return nil, fmt.Errorf("storage: id is required")
	}
	if opts.Type == "" {
		return nil, fmt.Errorf("storage: type is required")
	}

	params, err := opts.encode()
	if err != nil {
		return nil, err
	}

	var storage Storage
	if err := c.client.Create(ctx, "/storage", &storage, params); err != nil {
		return nil, err
	}

	return &storage, nil
}

// Update modifies an existing storage via PUT /storage/{storage}.
//
// +proxmox:rbac:path=/storage,method=PUT,privs=Datastore.Allocate,match=all
func (c *Client) Update(ctx context.Context, storageID string, opts *Storage) (*Storage, error) {
	params, err := opts.encode()
	if err != nil {
		return nil, err
	}

	var storage Storage
	if err := c.client.Update(ctx, "/storage/"+storageID, &storage, params); err != nil {
		return nil, err
	}
	return &storage, nil
}

// Delete removes a storage via DELETE /storage/{storage}.
//
// The storage must not be in use; Proxmox refuses to delete a storage
// that still holds references.
//
// +proxmox:rbac:path=/storage,method=DELETE,privs=Datastore.Allocate,match=all
func (c *Client) Delete(ctx context.Context, storageID string) error {
	return c.client.Delete(ctx, "/storage/"+storageID, nil, nil)
}
