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

package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	proxmox "github.com/sergelogvinov/go-proxmox-rest"
	"github.com/sergelogvinov/go-proxmox-rest/fakeapi"
	"github.com/sergelogvinov/go-proxmox-rest/nodes/qemu"
	"github.com/sergelogvinov/go-proxmox-rest/nodes/qemu/agent"
)

const (
	guestErrorClass = "GenericError"
	guestErrorDesc  = "failed to open /mnt/data: Permission denied"
)

// newAgent seeds a fake cluster with VM 100 running on pve1 with the guest
// agent enabled, and returns the VM's seeding handle and an agent client
// for pve1.
func newAgent(t *testing.T) (*fakeapi.VM, *agent.Client) {
	t.Helper()

	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"))

	enabled := true
	vm := cl.Node("pve1").AddVM(100,
		&qemu.Config{Agent: &qemu.Agent{Enabled: &enabled}},
		fakeapi.WithStatus(qemu.VMStatusRunning))

	return vm, cl.Client(t).Nodes("pve1").Qemu().Agent()
}

// run calls one agent command on VM 100 and returns its value, nil for a
// command that has none.
type run func(ctx context.Context, c *agent.Client) (any, error)

// command is one agent command that unwraps the {"result": ...} envelope:
// its wire name, a result the guest might send and what that decodes to.
type command struct {
	name       string
	wire       string
	run        run
	resultJSON string
	want       any
}

func commands() []command {
	return []command{
		{
			name:       "Ping",
			wire:       "ping",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return nil, c.Ping(ctx, 100) },
			resultJSON: `{}`,
		},
		{
			name:       "GetTime",
			wire:       "get-time",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return c.GetTime(ctx, 100) },
			resultJSON: `1762500000000000000`,
			want:       int64(1762500000000000000),
		},
		{
			name:       "Info",
			wire:       "info",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return c.Info(ctx, 100) },
			resultJSON: `{"version":"10.0.0","supported_commands":[{"name":"guest-ping","enabled":true,"success-response":true}]}`,
			want: &agent.Info{
				Version:           "10.0.0",
				SupportedCommands: []agent.SupportedCommand{{Name: "guest-ping", Enabled: true, SuccessResponse: true}},
			},
		},
		{
			name:       "FSFreezeStatus",
			wire:       "fsfreeze-status",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return c.FSFreezeStatus(ctx, 100) },
			resultJSON: `"frozen"`,
			want:       agent.FSFreezeStateFrozen,
		},
		{
			name:       "FSFreezeFreeze",
			wire:       "fsfreeze-freeze",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return c.FSFreezeFreeze(ctx, 100) },
			resultJSON: `3`,
			want:       3,
		},
		{
			name:       "FSFreezeThaw",
			wire:       "fsfreeze-thaw",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return c.FSFreezeThaw(ctx, 100) },
			resultJSON: `3`,
			want:       3,
		},
		{
			name:       "FSTrim",
			wire:       "fstrim",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return c.FSTrim(ctx, 100) },
			resultJSON: `{"paths":[{"path":"/","trimmed":4096,"minimum":0},{"path":"/boot","error":"not supported"}]}`,
			want: &agent.FSTrimResult{Paths: []agent.FSTrimPathResult{
				{Path: "/", Trimmed: 4096},
				{Path: "/boot", Error: "not supported"},
			}},
		},
		{
			name:       "NetworkGetInterfaces",
			wire:       "network-get-interfaces",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return c.NetworkGetInterfaces(ctx, 100) },
			resultJSON: `[{"name":"eth0","hardware-address":"bc:24:11:00:00:01"}]`,
			want:       []agent.NetworkInterface{{Name: "eth0", HardwareAddress: "bc:24:11:00:00:01"}},
		},
		{
			name:       "GetVCPUs",
			wire:       "get-vcpus",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return c.GetVCPUs(ctx, 100) },
			resultJSON: `[{"logical-id":0,"online":true,"can-offline":false}]`,
			want:       []agent.VCPU{{Online: true}},
		},
		{
			name:       "GetFSInfo",
			wire:       "get-fsinfo",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return c.GetFSInfo(ctx, 100) },
			resultJSON: `[{"name":"sda1","mountpoint":"/","type":"xfs","used-bytes":10,"total-bytes":100}]`,
			want:       []agent.FSInfo{{Name: "sda1", Mountpoint: "/", Type: "xfs", UsedBytes: 10, TotalBytes: 100}},
		},
		{
			name:       "GetMemoryBlocks",
			wire:       "get-memory-blocks",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return c.GetMemoryBlocks(ctx, 100) },
			resultJSON: `[{"phys-index":1,"online":true,"can-offline":true}]`,
			want:       []agent.MemoryBlock{{PhysIndex: 1, Online: true, CanOffline: true}},
		},
		{
			name:       "GetMemoryBlockInfo",
			wire:       "get-memory-block-info",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return c.GetMemoryBlockInfo(ctx, 100) },
			resultJSON: `{"size":134217728}`,
			want:       &agent.MemoryBlockInfo{Size: 134217728},
		},
		{
			name:       "SuspendHybrid",
			wire:       "suspend-hybrid",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return nil, c.SuspendHybrid(ctx, 100) },
			resultJSON: `null`,
		},
		{
			name:       "SuspendRAM",
			wire:       "suspend-ram",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return nil, c.SuspendRAM(ctx, 100) },
			resultJSON: `null`,
		},
		{
			name:       "SuspendDisk",
			wire:       "suspend-disk",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return nil, c.SuspendDisk(ctx, 100) },
			resultJSON: `null`,
		},
		{
			name:       "Shutdown",
			wire:       "shutdown",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return nil, c.Shutdown(ctx, 100) },
			resultJSON: `null`,
		},
		{
			name:       "GetHostname",
			wire:       "get-host-name",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return c.GetHostname(ctx, 100) },
			resultJSON: `{"host-name":"vm100"}`,
			want:       &agent.HostnameInfo{Hostname: "vm100"},
		},
		{
			name:       "GetOSInfo",
			wire:       "get-osinfo",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return c.GetOSInfo(ctx, 100) },
			resultJSON: `{"id":"fedora","pretty-name":"Fedora Linux"}`,
			want:       &agent.OSInfo{ID: "fedora", PrettyName: "Fedora Linux"},
		},
		{
			name:       "GetUsers",
			wire:       "get-users",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return c.GetUsers(ctx, 100) },
			resultJSON: `[{"user":"root","login-time":1762500000.5}]`,
			want:       []agent.User{{User: "root", LoginTime: 1762500000.5}},
		},
		{
			name:       "GetTimezone",
			wire:       "get-timezone",
			run:        func(ctx context.Context, c *agent.Client) (any, error) { return c.GetTimezone(ctx, 100) },
			resultJSON: `{"zone":"Europe/Zurich","offset":3600}`,
			want:       &agent.Timezone{Zone: "Europe/Zurich", Offset: 3600},
		},
	}
}

func isZero(v any) bool {
	return v == nil || reflect.ValueOf(v).IsZero()
}

func TestCommandsGuestError(t *testing.T) {
	for _, tt := range commands() {
		t.Run(tt.name, func(t *testing.T) {
			vm, c := newAgent(t)
			vm.FailAgentCommand(tt.wire, guestErrorClass, guestErrorDesc)

			got, err := tt.run(t.Context(), c)

			var guestErr *agent.GuestError
			if !errors.As(err, &guestErr) {
				t.Fatalf("error = %v, want a *GuestError", err)
			}

			if guestErr.Class != guestErrorClass || guestErr.Desc != guestErrorDesc {
				t.Errorf("GuestError = %+v, want the guest's class and desc", guestErr)
			}

			if !isZero(got) {
				t.Errorf("value = %+v on error, want zero", got)
			}
		})
	}
}

func TestCommandsDecodeResult(t *testing.T) {
	for _, tt := range commands() {
		t.Run(tt.name, func(t *testing.T) {
			vm, c := newAgent(t)
			vm.SetAgentResult(tt.wire, json.RawMessage(tt.resultJSON))

			got, err := tt.run(t.Context(), c)
			if err != nil {
				t.Fatalf("error = %v, want nil", err)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("value = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestGuestErrorDetection covers what is and is not a guest error, which
// is Proxmox's own rule: an "error" key holding an object with a "desc".
func TestGuestErrorDetection(t *testing.T) {
	getOSInfo := command{
		wire: "get-osinfo",
		run:  func(ctx context.Context, c *agent.Client) (any, error) { return c.GetOSInfo(ctx, 100) },
	}
	thaw := command{
		wire: "fsfreeze-thaw",
		run:  func(ctx context.Context, c *agent.Client) (any, error) { return c.FSFreezeThaw(ctx, 100) },
	}

	tests := []struct {
		name       string
		command    command
		resultJSON string
		want       any
		wantError  bool
	}{
		{name: "error with desc", command: getOSInfo, resultJSON: `{"error":{"class":"CommandNotFound","desc":"disabled"}}`, wantError: true},
		{name: "error with desc and no class", command: getOSInfo, resultJSON: `{"error":{"desc":"disabled"}}`, wantError: true},
		{name: "empty error object", command: getOSInfo, resultJSON: `{"error":{}}`, want: &agent.OSInfo{}},
		{name: "error without desc", command: getOSInfo, resultJSON: `{"error":{"class":"CommandNotFound"}}`, want: &agent.OSInfo{}},
		{name: "empty desc", command: getOSInfo, resultJSON: `{"error":{"class":"GenericError","desc":""}}`, want: &agent.OSInfo{}},
		{name: "error is a string", command: getOSInfo, resultJSON: `{"error":"boom"}`, want: &agent.OSInfo{}},
		{name: "error is null", command: getOSInfo, resultJSON: `{"error":null}`, want: &agent.OSInfo{}},
		{name: "error is an array", command: getOSInfo, resultJSON: `{"error":[{"desc":"x"}]}`, want: &agent.OSInfo{}},
		{name: "uppercase key", command: getOSInfo, resultJSON: `{"ERROR":{"class":"GenericError","desc":"x"}}`, want: &agent.OSInfo{}},
		{name: "capitalised key", command: getOSInfo, resultJSON: `{"Error":{"class":"GenericError","desc":"x"}}`, want: &agent.OSInfo{}},
		{name: "capitalised desc", command: getOSInfo, resultJSON: `{"error":{"class":"GenericError","Desc":"x"}}`, want: &agent.OSInfo{}},
		{name: "null result", command: thaw, resultJSON: `null`, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vm, c := newAgent(t)
			vm.SetAgentResult(tt.command.wire, json.RawMessage(tt.resultJSON))

			got, err := tt.command.run(t.Context(), c)

			var guestErr *agent.GuestError
			if errors.As(err, &guestErr) != tt.wantError {
				t.Fatalf("error = %v, want a *GuestError: %v", err, tt.wantError)
			}

			if tt.wantError {
				return
			}

			if err != nil {
				t.Fatalf("error = %v, want nil", err)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("value = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestMissingResult covers a reply with no "result" key at all, which
// Proxmox doesn't send and fakeapi therefore can't produce.
func TestMissingResult(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{}}`))
	}))
	t.Cleanup(srv.Close)

	c, err := proxmox.New(proxmox.ClientConfig{}, proxmox.WithURL(srv.URL))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })

	got, err := c.Nodes("pve1").Qemu().Agent().FSFreezeThaw(t.Context(), 100)
	if err != nil {
		t.Fatalf("FSFreezeThaw() error = %v, want nil", err)
	}

	if got != 0 {
		t.Errorf("FSFreezeThaw() = %d, want 0", got)
	}
}
