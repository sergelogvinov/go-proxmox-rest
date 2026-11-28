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

package storage

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
)

// listGetter serves a fixed GET /storage response and records the params.
type listGetter struct {
	storages []Storage
	params   map[string]string
}

func (g *listGetter) Get(_ context.Context, _ string, out any, params map[string]string) error {
	g.params = params
	*out.(*[]Storage) = slices.Clone(g.storages)

	return nil
}

func (g *listGetter) Create(context.Context, string, any, map[string]string) error { return nil }
func (g *listGetter) Update(context.Context, string, any, map[string]string) error { return nil }
func (g *listGetter) Delete(context.Context, string, any, map[string]string) error { return nil }

func TestListFilter(t *testing.T) {
	yes, no := true, false
	errBoom := errors.New("boom")

	tests := []struct {
		name    string
		filter  ListFilter
		params  map[string]string
		want    []string
		wantErr error
	}{
		{name: "zero filter", want: []string{"local", "nfs1", "zfs1"}},
		{
			name:   "type sent to API",
			filter: ListFilter{Type: "nfs"},
			params: map[string]string{"type": "nfs"},
			want:   []string{"local", "nfs1", "zfs1"},
		},
		{name: "storage id", filter: ListFilter{StorageID: "zfs1"}, want: []string{"zfs1"}},
		{name: "shared", filter: ListFilter{Shared: &yes}, want: []string{"nfs1"}},
		{name: "not shared", filter: ListFilter{Shared: &no}, want: []string{"local", "zfs1"}},
		{
			name: "match",
			filter: ListFilter{Shared: &no, Match: func(s *Storage) (bool, error) {
				return s.Type == "zfspool", nil
			}},
			want: []string{"zfs1"},
		},
		{
			name: "match error",
			filter: ListFilter{Match: func(*Storage) (bool, error) {
				return false, errBoom
			}},
			wantErr: errBoom,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &listGetter{storages: []Storage{
				{ID: "local", Type: "dir"},
				{ID: "nfs1", Type: "nfs", Shared: true},
				{ID: "zfs1", Type: "zfspool"},
			}}

			got, err := New(g).List(t.Context(), tt.filter)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("List() error = %v, want %v", err, tt.wantErr)
			}

			if !maps.Equal(g.params, tt.params) {
				t.Errorf("List() params = %v, want %v", g.params, tt.params)
			}

			ids := make([]string, 0, len(got))
			for _, s := range got {
				ids = append(ids, s.ID)
			}

			if tt.wantErr == nil && !slices.Equal(ids, tt.want) {
				t.Errorf("List() ids = %v, want %v", ids, tt.want)
			}
		})
	}
}
