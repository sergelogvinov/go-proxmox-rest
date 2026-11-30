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
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	proxmox "github.com/sergelogvinov/go-proxmox-rest"
	"github.com/sergelogvinov/go-proxmox-rest/cluster"
	"github.com/sergelogvinov/go-proxmox-rest/cluster/ha"
	"github.com/sergelogvinov/go-proxmox-rest/fakeapi"
	"github.com/sergelogvinov/go-proxmox-rest/nodes/lxc"
	"github.com/sergelogvinov/go-proxmox-rest/nodes/qemu"
	"github.com/sergelogvinov/go-proxmox-rest/nodes/storage"
	"github.com/sergelogvinov/go-proxmox-rest/nodes/tasks"
)

func TestClusterStatusAndResources(t *testing.T) {
	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1", "pve2", "pve3"))
	c := cl.Client(t)
	ctx := context.Background()

	status, err := c.Cluster().Status(ctx)
	if err != nil {
		t.Fatalf("cluster status: %v", err)
	}
	if status.Quorate != 1 {
		t.Fatalf("expected quorate cluster, got %+v", status)
	}
	if len(status.Nodes) != 3 {
		t.Fatalf("expected 3 nodes, got %d: %+v", len(status.Nodes), status.Nodes)
	}

	cl.Node("pve1").AddVM(100, &qemu.Config{Name: "web-01"})

	resources, err := c.Cluster().Resources().List(ctx, cluster.ListFilter{Type: cluster.ResourceTypeVM})
	if err != nil {
		t.Fatalf("cluster resources: %v", err)
	}
	if len(resources) != 1 || resources[0].VMID != 100 || resources[0].Name != "web-01" {
		t.Fatalf("unexpected resources: %+v", resources)
	}
}

func TestQemuLifecycle(t *testing.T) {
	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"))
	cores := 2
	cl.Node("pve1").AddVM(100, &qemu.Config{
		Name:  "web-01",
		Cores: &cores,
		SCSI:  map[int]qemu.Drive{0: {File: "local-lvm:vm-100-disk-0", Size: "20G"}},
	})

	c := cl.Client(t)
	ctx := context.Background()

	cfg, err := c.Nodes("pve1").Qemu().Config(ctx, 100, nil)
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if cfg.Name != "web-01" || cfg.SCSI[0].File != "local-lvm:vm-100-disk-0" {
		t.Fatalf("unexpected config: %+v", cfg)
	}

	status, err := c.Nodes("pve1").Qemu().Status(ctx, 100)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if status.Status != qemu.VMStatusStopped {
		t.Fatalf("expected stopped, got %s", status.Status)
	}

	tk, err := c.Nodes("pve1").Qemu().Start(ctx, 100, nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if tk.UPID() == "" {
		t.Fatal("expected non-empty UPID")
	}

	taskStatus, err := tk.Status(ctx)
	if err != nil {
		t.Fatalf("task status: %v", err)
	}
	if taskStatus.ExitStatus != "OK" {
		t.Fatalf("expected OK task, got %+v", taskStatus)
	}

	status, err = c.Nodes("pve1").Qemu().Status(ctx, 100)
	if err != nil {
		t.Fatalf("status after start: %v", err)
	}
	if status.Status != qemu.VMStatusRunning {
		t.Fatalf("expected running, got %s", status.Status)
	}
}

func TestQemuCreate(t *testing.T) {
	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"))
	c := cl.Client(t)
	ctx := context.Background()

	cores := 2
	memory := 2048
	tk, err := c.Nodes("pve1").Qemu().Create(ctx, &qemu.CreateOptions{
		VMID: 300,
		Config: qemu.Config{
			Name:   "created-01",
			Cores:  &cores,
			Memory: &qemu.Memory{Current: &memory},
			SCSI:   map[int]qemu.Drive{0: {File: "local-lvm:vm-300-disk-0", Size: "10G"}},
		},
		Start: true,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if tk.UPID() == "" {
		t.Fatal("expected non-empty UPID")
	}

	taskStatus, err := tk.Status(ctx)
	if err != nil {
		t.Fatalf("task status: %v", err)
	}
	if taskStatus.ExitStatus != "OK" {
		t.Fatalf("expected OK task, got %+v", taskStatus)
	}

	cfg, err := c.Nodes("pve1").Qemu().Config(ctx, 300, nil)
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if cfg.Name != "created-01" || cfg.SCSI[0].File != "local-lvm:vm-300-disk-0" {
		t.Fatalf("unexpected config: %+v", cfg)
	}

	status, err := c.Nodes("pve1").Qemu().Status(ctx, 300)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if status.Status != qemu.VMStatusRunning {
		t.Fatalf("expected running (Start: true), got %s", status.Status)
	}

	resources, err := c.Cluster().Resources().List(ctx, cluster.ListFilter{Type: cluster.ResourceTypeVM, VMID: 300})
	if err != nil {
		t.Fatalf("cluster resources: %v", err)
	}
	if len(resources) != 1 || resources[0].Name != "created-01" {
		t.Fatalf("expected the new guest in cluster resources, got %+v", resources)
	}

	if _, err := c.Nodes("pve1").Qemu().Create(ctx, &qemu.CreateOptions{VMID: 300}); err == nil {
		t.Fatal("expected an error creating a guest with an already-used vmid")
	}
}

func TestLXCLifecycle(t *testing.T) {
	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"))
	cores := 1
	cl.Node("pve1").AddContainer(200, &lxc.Config{
		Hostname: "ct-01",
		Cores:    &cores,
		RootFS:   &lxc.RootFS{Volume: "local-lvm:vm-200-disk-0", Size: "8G"},
	})

	c := cl.Client(t)
	ctx := context.Background()

	if _, err := c.Nodes("pve1").LXC().Config(ctx, 999, nil); !proxmox.IsNotFound(err) {
		t.Fatalf("expected IsNotFound for an unseeded container, got %v", err)
	}

	tk, err := c.Nodes("pve1").LXC().Start(ctx, 200, nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}

	status, err := c.Nodes("pve1").LXC().Status(ctx, 200)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if status.Status != lxc.StateRunning {
		t.Fatalf("expected running, got %s", status.Status)
	}
	if status.Name != "ct-01" {
		t.Fatalf("expected hostname to round-trip, got %q", status.Name)
	}
	_ = tk
}

func TestLXCCreate(t *testing.T) {
	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"))
	c := cl.Client(t)
	ctx := context.Background()

	cores := 2
	memory := 512
	tk, err := c.Nodes("pve1").LXC().Create(ctx, &lxc.CreateOptions{
		VMID:       300,
		OSTemplate: "local:vztmpl/debian-12-standard_12.2-1_amd64.tar.zst",
		Config: lxc.Config{
			Hostname: "created-01",
			Cores:    &cores,
			Memory:   &memory,
			RootFS:   &lxc.RootFS{Volume: "local-lvm:vm-300-disk-0", Size: "8G"},
		},
		Start: true,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if tk.UPID() == "" {
		t.Fatal("expected non-empty UPID")
	}

	taskStatus, err := tk.Status(ctx)
	if err != nil {
		t.Fatalf("task status: %v", err)
	}
	if taskStatus.ExitStatus != "OK" {
		t.Fatalf("expected OK task, got %+v", taskStatus)
	}

	cfg, err := c.Nodes("pve1").LXC().Config(ctx, 300, nil)
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	if cfg.Hostname != "created-01" || cfg.RootFS == nil || cfg.RootFS.Volume != "local-lvm:vm-300-disk-0" {
		t.Fatalf("unexpected config: %+v", cfg)
	}

	status, err := c.Nodes("pve1").LXC().Status(ctx, 300)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if status.Status != lxc.StateRunning {
		t.Fatalf("expected running (Start: true), got %s", status.Status)
	}

	resources, err := c.Cluster().Resources().List(ctx, cluster.ListFilter{Type: cluster.ResourceTypeVM, VMID: 300})
	if err != nil {
		t.Fatalf("cluster resources: %v", err)
	}
	if len(resources) != 1 || resources[0].Name != "created-01" {
		t.Fatalf("expected the new container in cluster resources, got %+v", resources)
	}

	if _, err := c.Nodes("pve1").LXC().Create(ctx, &lxc.CreateOptions{
		VMID:       300,
		OSTemplate: "local:vztmpl/debian-12-standard_12.2-1_amd64.tar.zst",
	}); err == nil {
		t.Fatal("expected an error creating a container with an already-used vmid")
	}
}

func TestStorageContentLifecycle(t *testing.T) {
	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"))
	cl.Node("pve1").AddStorage("local-lvm", "lvm", fakeapi.WithCapacity(500<<30, 100<<30, 400<<30))

	c := cl.Client(t)
	ctx := context.Background()

	volid, err := c.Nodes("pve1").Storage().Content("local-lvm").Create(ctx, &storage.CreateVolumeOptions{
		Filename: "vm-100-disk-1", VMID: 100, Size: "10G", Format: "raw",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	vols, err := c.Nodes("pve1").Storage().Content("local-lvm").List(ctx, &storage.ContentListOptions{VMID: 100})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(vols) != 1 || vols[0].VolID != volid {
		t.Fatalf("unexpected volumes: %+v", vols)
	}

	if _, err := c.Nodes("pve1").Storage().Content("local-lvm").Delete(ctx, volid, 0); err != nil {
		t.Fatalf("delete: %v", err)
	}

	vols, err = c.Nodes("pve1").Storage().Content("local-lvm").List(ctx, nil)
	if err != nil {
		t.Fatalf("list after delete: %v", err)
	}
	if len(vols) != 0 {
		t.Fatalf("expected no volumes after delete, got %+v", vols)
	}
}

func TestStorageContentCopy(t *testing.T) {
	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1", "pve2"))
	cl.Node("pve1").AddStorage("shared", "nfs", fakeapi.WithCapacity(500<<30, 100<<30, 400<<30),
		fakeapi.WithVolume(storage.Volume{VolID: "shared:vm-100-disk-0", VMID: 100, Format: "raw", Size: 10 << 30}))
	cl.Node("pve2").AddStorage("shared", "nfs", fakeapi.WithCapacity(500<<30, 100<<30, 400<<30))

	c := cl.Client(t)
	ctx := context.Background()

	// Same-node copy to a new volume name.
	tk, err := c.Nodes("pve1").Storage().Content("shared").Copy(ctx, "vm-100-disk-0", &storage.CopyOptions{
		Target: "vm-100-disk-1",
	})
	if err != nil {
		t.Fatalf("copy: %v", err)
	}
	if tk.UPID() == "" {
		t.Fatal("expected non-empty UPID")
	}

	taskStatus, err := tk.Status(ctx)
	if err != nil {
		t.Fatalf("task status: %v", err)
	}
	if taskStatus.ExitStatus != "OK" {
		t.Fatalf("expected OK task, got %+v", taskStatus)
	}

	vols, err := c.Nodes("pve1").Storage().Content("shared").List(ctx, nil)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(vols) != 2 {
		t.Fatalf("expected source and copy on pve1, got %+v", vols)
	}

	// Cross-node move to pve2's copy of the same shared storage.
	if _, err := c.Nodes("pve1").Storage().Content("shared").Copy(ctx, "vm-100-disk-0", &storage.CopyOptions{
		Target:     "vm-100-disk-2",
		TargetNode: "pve2",
	}); err != nil {
		t.Fatalf("cross-node copy: %v", err)
	}

	vols, err = c.Nodes("pve2").Storage().Content("shared").List(ctx, nil)
	if err != nil {
		t.Fatalf("list on pve2: %v", err)
	}
	if len(vols) != 1 || vols[0].VolID != "shared:vm-100-disk-2" {
		t.Fatalf("expected the copy on pve2, got %+v", vols)
	}

	// A source volume that doesn't exist.
	if _, err := c.Nodes("pve1").Storage().Content("shared").Copy(ctx, "does-not-exist", &storage.CopyOptions{
		Target: "vm-100-disk-3",
	}); !proxmox.IsNotFound(err) {
		t.Fatalf("expected IsNotFound copying an absent volume, got %v", err)
	}
}

func TestStorageContentCopyListsRunningTarget(t *testing.T) {
	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"), fakeapi.WithManualTasks())
	cl.Node("pve1").AddStorage("local-lvm", "lvmthin",
		fakeapi.WithVolume(storage.Volume{VolID: "local-lvm:vm-100-disk-0", VMID: 100, Format: "raw", Size: 10 << 30}))

	c := cl.Client(t)
	ctx := context.Background()
	content := c.Nodes("pve1").Storage().Content("local-lvm")

	listed := func(volid string) *storage.Volume {
		t.Helper()

		vols, err := content.List(ctx, nil)
		if err != nil {
			t.Fatalf("list: %v", err)
		}

		for i := range vols {
			if vols[i].VolID == volid {
				return &vols[i]
			}
		}

		return nil
	}

	tk, err := content.Copy(ctx, "vm-100-disk-0", &storage.CopyOptions{Target: "vm-100-disk-1"})
	if err != nil {
		t.Fatalf("copy: %v", err)
	}

	// Proxmox allocates the target before it writes it, so the target is
	// listed at full size while the copy still runs.
	if vol := listed("local-lvm:vm-100-disk-1"); vol == nil || vol.Size != 10<<30 {
		t.Fatalf("expected the running copy's target listed at 10 GiB, got %+v", vol)
	}
	if _, err := content.Copy(ctx, "vm-100-disk-0", &storage.CopyOptions{Target: "vm-100-disk-1"}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected a second copy to the running copy's target refused, got %v", err)
	}

	cl.Tasks().Complete(tk.UPID())

	// A Fail after Complete changes nothing.
	cl.Tasks().Fail(tk.UPID(), "late")

	status, err := tk.Status(ctx)
	if err != nil {
		t.Fatalf("task status: %v", err)
	}
	if status.ExitStatus != "OK" {
		t.Fatalf("expected the completed copy to stay OK after a late Fail, got %+v", status)
	}
	if vol := listed("local-lvm:vm-100-disk-1"); vol == nil {
		t.Fatal("expected the completed copy's target listed")
	}

	// A failed copy frees its target.
	tk, err = content.Copy(ctx, "vm-100-disk-0", &storage.CopyOptions{Target: "vm-100-disk-2"})
	if err != nil {
		t.Fatalf("copy: %v", err)
	}
	if vol := listed("local-lvm:vm-100-disk-2"); vol == nil {
		t.Fatal("expected the running copy's target listed")
	}

	cl.Tasks().Fail(tk.UPID(), "command 'dd' failed: exit code 1")

	if vol := listed("local-lvm:vm-100-disk-2"); vol != nil {
		t.Fatalf("expected the failed copy's target freed, got %+v", vol)
	}

	// A stopped copy leaves its target behind, as it can on Proxmox.
	tk, err = content.Copy(ctx, "vm-100-disk-0", &storage.CopyOptions{Target: "vm-100-disk-3"})
	if err != nil {
		t.Fatalf("copy: %v", err)
	}
	if err := tk.Stop(ctx); err != nil {
		t.Fatalf("stop: %v", err)
	}

	if vol := listed("local-lvm:vm-100-disk-3"); vol == nil {
		t.Fatal("expected the stopped copy to leave its target")
	}

	// A copy failed through AsFailedTask leaves its target behind.
	cl.FailRequests("POST /nodes/{node}/storage/{storage}/content/{volume...}", fakeapi.AsFailedTask())

	tk, err = content.Copy(ctx, "vm-100-disk-0", &storage.CopyOptions{Target: "vm-100-disk-4"})
	if err != nil {
		t.Fatalf("copy: %v", err)
	}

	cl.ClearFaults()

	// Under manual tasks the fault fails the task when it completes.
	cl.Tasks().Complete(tk.UPID())

	status, err = tk.Status(ctx)
	if err != nil {
		t.Fatalf("task status: %v", err)
	}
	if status.Status != tasks.StateStopped || status.ExitStatus == "OK" {
		t.Fatalf("expected the copy failed through AsFailedTask, got %+v", status)
	}
	if vol := listed("local-lvm:vm-100-disk-4"); vol == nil {
		t.Fatal("expected the copy failed through AsFailedTask to leave its target")
	}
}

// TestStorageContentCopyFailKeepsLaterVolume fails a copy whose target was
// deleted and taken by a second copy while it ran: Fail must free only the
// volume the failing copy allocated, not the one now under that name.
func TestStorageContentCopyFailKeepsLaterVolume(t *testing.T) {
	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"), fakeapi.WithManualTasks())
	cl.Node("pve1").AddStorage("local-lvm", "lvmthin",
		fakeapi.WithVolume(storage.Volume{VolID: "local-lvm:vm-100-disk-0", VMID: 100, Format: "raw", Size: 10 << 30}))

	c := cl.Client(t)
	ctx := context.Background()
	content := c.Nodes("pve1").Storage().Content("local-lvm")

	first, err := content.Copy(ctx, "vm-100-disk-0", &storage.CopyOptions{Target: "vm-100-disk-1"})
	if err != nil {
		t.Fatalf("copy: %v", err)
	}

	del, err := content.Delete(ctx, "vm-100-disk-1", 0)
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	cl.Tasks().Complete(del.UPID())

	second, err := content.Copy(ctx, "vm-100-disk-0", &storage.CopyOptions{Target: "vm-100-disk-1"})
	if err != nil {
		t.Fatalf("second copy: %v", err)
	}

	cl.Tasks().Fail(first.UPID(), "command 'dd' failed: exit code 1")
	cl.Tasks().Complete(second.UPID())

	if _, err := content.Get(ctx, "vm-100-disk-1"); err != nil {
		t.Fatalf("expected the second copy's target kept after the first copy failed, got %v", err)
	}
}

// TestManualTasksCompleteRacingFail completes and fails each task at once
// from two goroutines: whichever wins, the task's outcome must match the
// state, so a started VM reports OK and a failed start leaves it stopped
// (run with -race).
func TestManualTasksCompleteRacingFail(t *testing.T) {
	const vms = 50

	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"), fakeapi.WithManualTasks())
	for vmid := 100; vmid < 100+vms; vmid++ {
		cl.Node("pve1").AddVM(vmid, &qemu.Config{Name: "web"})
	}

	c := cl.Client(t)
	ctx := context.Background()

	for vmid := 100; vmid < 100+vms; vmid++ {
		tk, err := c.Nodes("pve1").Qemu().Start(ctx, vmid, nil)
		if err != nil {
			t.Fatalf("start %d: %v", vmid, err)
		}

		done := make(chan struct{})
		go func() {
			defer close(done)
			cl.Tasks().Fail(tk.UPID(), "boom")
		}()
		cl.Tasks().Complete(tk.UPID())
		<-done

		ts, err := tk.Status(ctx)
		if err != nil {
			t.Fatalf("task status %d: %v", vmid, err)
		}
		vm, err := c.Nodes("pve1").Qemu().Status(ctx, vmid)
		if err != nil {
			t.Fatalf("status %d: %v", vmid, err)
		}

		if started := vm.Status == qemu.VMStatusRunning; started != (ts.ExitStatus == "OK") {
			t.Fatalf("VM %d: task exit %q but VM %s", vmid, ts.ExitStatus, vm.Status)
		}
	}
}

// TestStorageContentCopyFailFreesTargetAtOnce lists the storage while a
// copy is failed: once its task reports failed, its target must be gone
// (run with -race).
func TestStorageContentCopyFailFreesTargetAtOnce(t *testing.T) {
	const copies = 50

	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"), fakeapi.WithManualTasks())
	cl.Node("pve1").AddStorage("local-lvm", "lvmthin",
		fakeapi.WithVolume(storage.Volume{VolID: "local-lvm:vm-100-disk-0", VMID: 100, Format: "raw", Size: 10 << 30}))

	c := cl.Client(t)
	ctx := context.Background()
	content := c.Nodes("pve1").Storage().Content("local-lvm")

	for i := 1; i <= copies; i++ {
		name := fmt.Sprintf("vm-100-disk-%d", i)

		tk, err := content.Copy(ctx, "vm-100-disk-0", &storage.CopyOptions{Target: name})
		if err != nil {
			t.Fatalf("copy %s: %v", name, err)
		}

		done := make(chan struct{})
		go func() {
			defer close(done)
			cl.Tasks().Fail(tk.UPID(), "boom")
		}()

		for {
			ts, err := tk.Status(ctx)
			if err != nil {
				t.Fatalf("task status %s: %v", name, err)
			}
			if ts.Status != tasks.StateStopped {
				continue
			}

			if _, err := content.Get(ctx, name); err == nil {
				t.Fatalf("%s: the copy reports failed but its target is still listed", name)
			}

			break
		}

		<-done
	}
}

func TestManualTasks(t *testing.T) {
	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"), fakeapi.WithManualTasks())
	cl.Node("pve1").AddVM(100, &qemu.Config{Name: "web-01"})

	c := cl.Client(t)
	ctx := context.Background()

	tk, err := c.Nodes("pve1").Qemu().Start(ctx, 100, nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}

	status, err := c.Nodes("pve1").Qemu().Status(ctx, 100)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if status.Status != qemu.VMStatusStopped {
		t.Fatalf("expected the manual task to not have applied yet, got %s", status.Status)
	}

	cl.Tasks().Complete(tk.UPID())

	status, err = c.Nodes("pve1").Qemu().Status(ctx, 100)
	if err != nil {
		t.Fatalf("status after complete: %v", err)
	}
	if status.Status != qemu.VMStatusRunning {
		t.Fatalf("expected running after Complete, got %s", status.Status)
	}
}

// TestManualTasksCompleteWhileStarting completes tasks from another
// goroutine as soon as they show up, as a test polling Running does: a task
// must be complete-able the moment it is listed (run with -race).
func TestManualTasksCompleteWhileStarting(t *testing.T) {
	const vms = 50

	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"), fakeapi.WithManualTasks())
	for vmid := 100; vmid < 100+vms; vmid++ {
		cl.Node("pve1").AddVM(vmid, &qemu.Config{Name: "web"})
	}

	c := cl.Client(t)
	ctx := context.Background()

	stop := make(chan struct{})
	done := make(chan struct{})

	go func() {
		defer close(done)

		for {
			select {
			case <-stop:
				return
			default:
			}

			for _, upid := range cl.Tasks().Running() {
				cl.Tasks().Complete(upid)
			}
		}
	}()

	for vmid := 100; vmid < 100+vms; vmid++ {
		if _, err := c.Nodes("pve1").Qemu().Start(ctx, vmid, nil); err != nil {
			t.Fatalf("start %d: %v", vmid, err)
		}
	}

	deadline := time.Now().Add(5 * time.Second)
	for len(cl.Tasks().Running()) > 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}

	close(stop)
	<-done

	for vmid := 100; vmid < 100+vms; vmid++ {
		status, err := c.Nodes("pve1").Qemu().Status(ctx, vmid)
		if err != nil {
			t.Fatalf("status %d: %v", vmid, err)
		}
		if status.Status != qemu.VMStatusRunning {
			t.Fatalf("VM %d: expected running once its task was completed, got %s", vmid, status.Status)
		}
	}
}

func TestTasksWait(t *testing.T) {
	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"))
	cl.Node("pve1").AddVM(100, &qemu.Config{Name: "web-01"})

	c := cl.Client(t)
	ctx := context.Background()

	// Instant mode: the task is already stopped by the time Start
	// returns, so Wait must return immediately without ever polling.
	tk, err := c.Nodes("pve1").Qemu().Start(ctx, 100, nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}

	if err := tk.Wait(ctx, nil); err != nil {
		t.Fatalf("wait: %v", err)
	}
}

func TestTasksWaitFailed(t *testing.T) {
	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"), fakeapi.WithManualTasks())
	cl.Node("pve1").AddVM(100, &qemu.Config{Name: "web-01"})

	c := cl.Client(t)
	ctx := context.Background()

	tk, err := c.Nodes("pve1").Qemu().Start(ctx, 100, nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}

	waitErr := make(chan error, 1)
	go func() {
		waitErr <- tk.Wait(ctx, &tasks.WaitOptions{
			PollInterval: 20 * time.Millisecond,
			Timeout:      2 * time.Second,
		})
	}()

	time.Sleep(50 * time.Millisecond)
	cl.Tasks().Fail(tk.UPID(), "boom")

	err = <-waitErr

	var failed *tasks.FailedError
	if !errors.As(err, &failed) {
		t.Fatalf("expected a *tasks.FailedError, got %v", err)
	}
	if failed.UPID != tk.UPID() || failed.ExitStatus != "boom" {
		t.Fatalf("unexpected FailedError: %+v", failed)
	}
}

func TestTasksWaitTimeout(t *testing.T) {
	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"), fakeapi.WithManualTasks())
	cl.Node("pve1").AddVM(100, &qemu.Config{Name: "web-01"})

	c := cl.Client(t)
	ctx := context.Background()

	// Never completed: Wait must give up once its Timeout elapses.
	tk, err := c.Nodes("pve1").Qemu().Start(ctx, 100, nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}

	err = tk.Wait(ctx, &tasks.WaitOptions{
		PollInterval: 10 * time.Millisecond,
		Timeout:      50 * time.Millisecond,
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected an error wrapping context.DeadlineExceeded, got %v", err)
	}
}

func TestFailNode(t *testing.T) {
	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1", "pve2", "pve3"))
	c := cl.Client(t)
	ctx := context.Background()

	cl.FailNode("pve3", fakeapi.FailureUnreachable)

	if _, err := c.Nodes("pve3").Status(ctx); !proxmox.IsUnexpected(err) {
		t.Fatalf("expected IsUnexpected error, got %v", err)
	}

	status, err := c.Cluster().Status(ctx)
	if err != nil {
		t.Fatalf("cluster status: %v", err)
	}
	if status.Quorate != 1 {
		t.Fatalf("expected 2/3 nodes to still form quorum, got %+v", status)
	}

	pve3Online := -1
	for _, n := range status.Nodes {
		if n.Name == "pve3" {
			pve3Online = n.Online
		}
	}
	if pve3Online != 0 {
		t.Fatalf("expected pve3 to be reported offline, got online=%d", pve3Online)
	}

	cl.RecoverNode("pve3")
	if _, err := c.Nodes("pve3").Status(ctx); err != nil {
		t.Fatalf("expected pve3 to recover, got %v", err)
	}
}

func TestHARules(t *testing.T) {
	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1", "pve2"),
		fakeapi.WithHARule("rule-a", ha.RuleTypeNodeAffinity, []string{"vm:100"},
			fakeapi.WithHARuleNodes("pve1:1")),
		fakeapi.WithHARule("rule-b", ha.RuleTypeResourceAffinity, []string{"vm:100", "vm:101"},
			fakeapi.WithHARuleAffinity(ha.RuleAffinityPositive)),
	)
	c := cl.Client(t)
	ctx := context.Background()

	rules, err := c.Cluster().HA().Rules().List(ctx, "", "")
	if err != nil {
		t.Fatalf("list ha rules: %v", err)
	}
	if len(rules) != 2 {
		t.Fatalf("expected 2 ha rules, got %d: %+v", len(rules), rules)
	}

	nodeAffinity, err := c.Cluster().HA().Rules().List(ctx, ha.RuleTypeNodeAffinity, "")
	if err != nil {
		t.Fatalf("list node-affinity ha rules: %v", err)
	}
	if len(nodeAffinity) != 1 || nodeAffinity[0].Rule != "rule-a" {
		t.Fatalf("expected only rule-a, got %+v", nodeAffinity)
	}

	byResource, err := c.Cluster().HA().Rules().List(ctx, "", "vm:101")
	if err != nil {
		t.Fatalf("list ha rules by resource: %v", err)
	}
	if len(byResource) != 1 || byResource[0].Rule != "rule-b" {
		t.Fatalf("expected only rule-b, got %+v", byResource)
	}

	rule, err := c.Cluster().HA().Rules().Get(ctx, "rule-a")
	if err != nil {
		t.Fatalf("get ha rule: %v", err)
	}
	if rule.Nodes != "pve1:1" {
		t.Fatalf("expected nodes pve1:1, got %q", rule.Nodes)
	}

	if err := c.Cluster().HA().Rules().Delete(ctx, "rule-b"); err != nil {
		t.Fatalf("delete ha rule: %v", err)
	}
	if _, err := c.Cluster().HA().Rules().Get(ctx, "rule-b"); !proxmox.IsNotFound(err) {
		t.Fatalf("expected IsNotFound after delete, got %v", err)
	}
}

// TestHAGroupsMigrated covers WithHAGroupsMigrated: a cluster whose HA
// groups have been migrated to HA rules rejects GET /cluster/ha/groups
// with a 500 whose message conveys the migration, and node-affinity rules
// remain listable as the replacement.
func TestHAGroupsMigrated(t *testing.T) {
	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"),
		fakeapi.WithHAGroupsMigrated(),
		fakeapi.WithHARule("rule-a", ha.RuleTypeNodeAffinity, []string{"vm:100"},
			fakeapi.WithHARuleNodes("pve1:1")),
	)
	c := cl.Client(t)
	ctx := context.Background()

	_, err := c.Cluster().HA().Groups().List(ctx)

	var apiErr *proxmox.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *proxmox.APIError, got %v (%T)", err, err)
	}
	if apiErr.StatusCode != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", apiErr.StatusCode)
	}
	if !strings.Contains(apiErr.Message, "ha groups have been migrated to rules") {
		t.Fatalf("expected migrated-groups message, got %q", apiErr.Message)
	}

	rules, err := c.Cluster().HA().Rules().List(ctx, ha.RuleTypeNodeAffinity, "")
	if err != nil {
		t.Fatalf("list ha rules: %v", err)
	}
	if len(rules) != 1 || rules[0].Rule != "rule-a" {
		t.Fatalf("expected only rule-a, got %+v", rules)
	}
}

// TestHAGroupsMigratedBehindReverseProxy covers WithHAGroupsMigrated with
// WithReverseProxy: the proxy replaces pveproxy's reason phrase with the
// standard text, so the migration message must come from the JSON body.
func TestHAGroupsMigratedBehindReverseProxy(t *testing.T) {
	cl := fakeapi.NewCluster(t, fakeapi.WithNodes("pve1"),
		fakeapi.WithReverseProxy(),
		fakeapi.WithHAGroupsMigrated(),
	)
	c := cl.Client(t)

	_, err := c.Cluster().HA().Groups().List(context.Background())

	var apiErr *proxmox.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *proxmox.APIError, got %v (%T)", err, err)
	}
	if apiErr.StatusCode != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", apiErr.StatusCode)
	}
	if !strings.Contains(apiErr.Message, "ha groups have been migrated to rules") {
		t.Fatalf("expected migrated-groups message, got %q", apiErr.Message)
	}
}
