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

package fakeapi_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	proxmox "github.com/sergelogvinov/go-proxmox-rest"
	"github.com/sergelogvinov/go-proxmox-rest/fakeapi"
	"github.com/sergelogvinov/go-proxmox-rest/nodes/qemu"
	"github.com/sergelogvinov/go-proxmox-rest/nodes/qemu/agent"
)

func TestAgentCommand(t *testing.T) {
	enabled, disabled := true, false

	tests := []struct {
		name        string
		cfg         *qemu.Config
		status      qemu.VMStatus
		seed        func(vm *fakeapi.VM)
		wantStatus  int
		wantMessage string
	}{
		{
			name:   "seeded result",
			cfg:    &qemu.Config{Agent: &qemu.Agent{Enabled: &enabled}},
			status: qemu.VMStatusRunning,
			seed:   func(vm *fakeapi.VM) { vm.SetAgentResult("get-host-name", agent.HostnameInfo{Hostname: "vm100"}) },
		},
		{
			name:        "unseeded command",
			cfg:         &qemu.Config{Agent: &qemu.Agent{Enabled: &enabled}},
			status:      qemu.VMStatusRunning,
			seed:        func(*fakeapi.VM) {},
			wantStatus:  http.StatusInternalServerError,
			wantMessage: "no agent result seeded",
		},
		{
			name:        "guest stopped",
			cfg:         &qemu.Config{Agent: &qemu.Agent{Enabled: &enabled}},
			status:      qemu.VMStatusStopped,
			seed:        func(vm *fakeapi.VM) { vm.SetAgentResult("get-host-name", agent.HostnameInfo{}) },
			wantStatus:  http.StatusInternalServerError,
			wantMessage: "VM 100 is not running",
		},
		{
			name:        "agent disabled",
			cfg:         &qemu.Config{Agent: &qemu.Agent{Enabled: &disabled}},
			status:      qemu.VMStatusRunning,
			seed:        func(vm *fakeapi.VM) { vm.SetAgentResult("get-host-name", agent.HostnameInfo{}) },
			wantStatus:  http.StatusInternalServerError,
			wantMessage: "No QEMU guest agent configured",
		},
		{
			name:        "agent not configured",
			cfg:         &qemu.Config{},
			status:      qemu.VMStatusRunning,
			seed:        func(vm *fakeapi.VM) { vm.SetAgentResult("get-host-name", agent.HostnameInfo{}) },
			wantStatus:  http.StatusInternalServerError,
			wantMessage: "No QEMU guest agent configured",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"))
			tt.seed(cl.Node("pve1").AddVM(100, tt.cfg, fakeapi.WithStatus(tt.status)))

			got, err := cl.Client(t).Nodes("pve1").Qemu().Agent().GetHostname(t.Context(), 100)

			if tt.wantStatus == 0 {
				if err != nil {
					t.Fatalf("GetHostname() error = %v", err)
				}
				if got.Hostname != "vm100" {
					t.Errorf("Hostname = %q, want %q", got.Hostname, "vm100")
				}
				return
			}

			var apiErr *proxmox.APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("error = %v, want an *APIError", err)
			}
			if apiErr.StatusCode != tt.wantStatus || !strings.Contains(apiErr.Message, tt.wantMessage) {
				t.Errorf("APIError = %d %q, want %d containing %q", apiErr.StatusCode, apiErr.Message, tt.wantStatus, tt.wantMessage)
			}
		})
	}
}

func TestAgentCommandUnknownVM(t *testing.T) {
	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"))

	if err := cl.Client(t).Nodes("pve1").Qemu().Agent().Ping(t.Context(), 999); !proxmox.IsNotFound(err) {
		t.Fatalf("Ping() error = %v, want IsNotFound", err)
	}
}

func TestFailAgentCommand(t *testing.T) {
	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"))

	enabled := true
	cl.Node("pve1").AddVM(100, &qemu.Config{Agent: &qemu.Agent{Enabled: &enabled}}, fakeapi.WithStatus(qemu.VMStatusRunning)).
		FailAgentCommand("fsfreeze-freeze", "GenericError", "Permission denied")

	_, err := cl.Client(t).Nodes("pve1").Qemu().Agent().FSFreezeFreeze(t.Context(), 100)

	var guestErr *agent.GuestError
	if !errors.As(err, &guestErr) {
		t.Fatalf("FSFreezeFreeze() error = %v, want a *GuestError", err)
	}
	if guestErr.Class != "GenericError" || guestErr.Desc != "Permission denied" {
		t.Errorf("GuestError = %+v, want GenericError: Permission denied", guestErr)
	}
}
