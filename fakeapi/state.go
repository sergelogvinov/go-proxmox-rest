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

package fakeapi

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/sergelogvinov/go-proxmox-rest/nodes/lxc"
	"github.com/sergelogvinov/go-proxmox-rest/nodes/qemu"
	"github.com/sergelogvinov/go-proxmox-rest/nodes/storage"
)

// defaultNodeCores and defaultNodeMemory are the node hardware totals
// reported by a node seeded via WithNodes before Node.SetResources
// customizes them.
const (
	defaultNodeCores  = 4
	defaultNodeMemory = 8 << 30 // 8 GiB
)

// clusterState is the single mutex-guarded model backing a Cluster. Every
// handler reads/writes through it while holding mu, so the fake is safe
// under concurrent requests and t.Parallel().
type clusterState struct {
	mu sync.Mutex

	name     string
	nodes    map[string]*nodeState
	haGroups map[string]*haGroupState
	haRules  map[string]*haRuleState
	tasks    map[string]*taskState
	tickets  map[string]string // PVEAuthCookie value -> username
	faults   map[string]*fault // "METHOD /path/pattern" -> fault, see FailRequests
	pools    map[string]*poolState
	taskSeq  int64
	manual   bool

	// haGroupsMigrated makes GET /cluster/ha/groups behave the way a real
	// Proxmox cluster does once its HA groups have been migrated to HA
	// rules: a 500 whose message is "cannot index groups: ha groups have
	// been migrated to rules", instead of the seeded haGroups. See
	// WithHAGroupsMigrated.
	haGroupsMigrated bool

	// reverseProxy models a reverse proxy in front of the cluster: errors
	// pveproxy sends in the status line's reason phrase arrive with the
	// standard reason text instead, their message in the JSON body. See
	// WithReverseProxy.
	reverseProxy bool
}

// nodeState is one cluster member: its online/failure state, seeded
// storages, and seeded guests.
type nodeState struct {
	// cs is the owning clusterState, whose mutex guards every field
	// below (including nested storageState/vmState/containerState
	// values) — a back-reference so node-scoped handlers, which receive
	// only a *nodeState from withNode, can still lock/unlock it.
	cs *clusterState

	name     string
	online   bool
	failing  bool
	failMode FailureMode

	// cores/memTotal are the node's reported hardware totals (GET
	// /nodes/{node}/status and the "node" entries in GET
	// /cluster/resources). Not part of docs/fakeapi.md's v1 sketch, which
	// only seeds node names — added so a caller can model realistically
	// sized nodes; see Node.SetResources.
	cores    int
	memTotal int64
	cpuModel string

	storages   map[string]*storageState
	guests     map[int]*vmState        // QEMU, keyed by VMID
	containers map[int]*containerState // LXC, keyed by VMID
}

// haGroupState is one HA group, backing GET /cluster/ha/groups and
// GET/PUT/DELETE /cluster/ha/groups/{group}. A typed struct rather than
// the flat wire-parameter map vmState/containerState use for guest
// config: HA groups have a small, fixed set of fields and no unexported
// encode/decode to route around (see vmState's doc comment for why guest
// config takes the other approach), so it follows storageState's shape
// instead.
type haGroupState struct {
	id         string
	nodes      string
	comment    string
	nofailback bool
	restricted bool
}

// haRuleState is one HA rule, backing GET /cluster/ha/rules and
// GET/PUT/DELETE /cluster/ha/rules/{rule} — the migrated-to-rules
// replacement for haGroupState. Follows the same typed-struct shape (a
// rule has a small, fixed set of fields, same as a group).
type haRuleState struct {
	id        string
	typ       string
	resources []string
	nodes     string // node-affinity rules only
	affinity  string // resource-affinity rules only
	strict    bool
	disable   bool
	comment   string
}

// storageState is one storage as seen from a single node.
type storageState struct {
	id      string
	typ     string
	shared  bool
	content []storage.Volume
	// contentTypes are the content types the storage accepts; empty
	// means every type. See WithContentTypes.
	contentTypes []string
	total        int64
	used         int64
	avail        int64

	// copyTargets marks each target a copy allocated, by volid, so the
	// copy's Fail frees that volume and not a later one that took its
	// name. removeVolume clears the mark.
	copyTargets map[string]*copyTarget
}

// copyTarget marks one copy's target in storageState.copyTargets. Each
// copy holds its own pointer, so a later copy to the same name never
// matches it.
type copyTarget struct {
	volid string
}

// vmState is one QEMU guest.
//
// docs/fakeapi.md §6 sketches cfg as a live qemu.Config so "a guest's disks
// are not a separate model." It is stored instead as the same flat
// wire-parameter map[string]string the client itself sends (params.Encode's
// output — see flattenConfig), which achieves the same goal by
// construction: update handlers merge the request's parameters into it
// key by key, and GET just re-serves the map as a JSON object of strings,
// which params.Decode parses exactly as it would a real Proxmox response
// (it already tolerates numbers/bools arriving as JSON strings). No config
// grammar is duplicated here.
type vmState struct {
	vmid      int
	node      string
	cfg       map[string]string
	status    qemu.VMStatus
	startedAt time.Time

	// fwOptions and fwRules are the guest's firewall options and rule
	// list, stored as wire-parameter maps like cfg; a rule's position is
	// its index.
	fwOptions map[string]string
	fwRules   []map[string]string

	// agentResults holds each guest agent command's seeded result, keyed
	// by command name. See VM.SetAgentResult and VM.FailAgentCommand.
	agentResults map[string]json.RawMessage
}

// poolState is one resource pool and its QEMU guest members, in the
// order they joined.
type poolState struct {
	id      string
	comment string
	vmids   []int
}

// containerState is one LXC container, the same shape as vmState. LXC
// coverage is called out as a v2/future addition in docs/fakeapi.md §13;
// it's included here from the start since the fakeapi.md worked example
// this package supports (examples/fakeapi) seeds both guest types.
type containerState struct {
	vmid      int
	node      string
	cfg       map[string]string
	status    lxc.State
	startedAt time.Time
}

// taskState is one async task/UPID (see tasks.go).
type taskState struct {
	upid      string
	node      string
	typ       string
	id        string
	user      string
	running   bool
	ok        bool
	errMsg    string
	startTime int64
	endTime   int64

	// apply is the staged mutation under WithManualTasks; nil once the
	// task has completed (instant mode never needs it, so it's set only
	// long enough to let TaskController.Complete run it).
	apply func() error

	// undo frees the work a task makes visible before it ends, when Fail
	// ends the task (see startTaskWithUndo). Unlike apply, it runs with
	// state.mu held, so the task reports failed and its work is gone at
	// once.
	undo func()

	// ending is set once Complete, Fail or Stop has claimed the task (see
	// claimTask), so only the first of them decides its outcome, even
	// while Complete still runs apply.
	ending bool
}

// newClusterState builds an empty state; ClusterOptions populate it.
func newClusterState() *clusterState {
	return &clusterState{
		name:     "fakeapi",
		nodes:    map[string]*nodeState{},
		haGroups: map[string]*haGroupState{},
		haRules:  map[string]*haRuleState{},
		tasks:    map[string]*taskState{},
		faults:   map[string]*fault{},
		pools:    map[string]*poolState{},
	}
}

func newNodeState(cs *clusterState, name string) *nodeState {
	return &nodeState{
		cs:         cs,
		name:       name,
		online:     true,
		cores:      defaultNodeCores,
		memTotal:   defaultNodeMemory,
		cpuModel:   "FakeAPI vCPU",
		storages:   map[string]*storageState{},
		guests:     map[int]*vmState{},
		containers: map[int]*containerState{},
	}
}
