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
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

// fakeTaskUser is the user every fake task is attributed to.
const fakeTaskUser = "root@pam!fakeapi"

// errTaskStopped is finishTask's error for a task terminated via
// handleTaskStop (DELETE .../tasks/{upid}), matching real Proxmox's
// ExitStatus text for a manually stopped task.
var errTaskStopped = errors.New("task stopped")

// newUPID mints a UPID in the same shape real Proxmox uses:
// UPID:{node}:{pid}:{pstart}:{starttime}:{type}:{id}:{user}:, so code
// that parses or logs a UPID sees realistic input. Must be called with
// state.mu held (it consumes state.taskSeq).
func newUPID(state *clusterState, node, typ, id string) (upid string, startTime int64) {
	state.taskSeq++
	seq := state.taskSeq
	startTime = time.Now().Unix()

	upid = fmt.Sprintf("UPID:%s:%08X:%08X:%08X:%s:%s:%s:",
		node, seq, seq, startTime, typ, id, fakeTaskUser)

	return upid, startTime
}

// startTask records a new task and, in the default instant mode, runs
// apply synchronously before returning — so
// Tasks().Status(ctx, node, upid) immediately reports StateStopped/"OK".
// Under WithManualTasks, apply is staged instead: the task is left
// running until a test calls TaskController.Complete or Fail. Either way
// the returned UPID is what handlers should hand back to the client. ctx
// is the request's: an AsFailedTask fault in it fails the task.
func (s *clusterState) startTask(ctx context.Context, node, typ, id string, apply func() error) string {
	return s.startTaskWithUndo(ctx, node, typ, id, apply, nil)
}

// startTaskWithUndo is startTask for a task whose work real Proxmox makes
// visible before the task ends, such as a copy's target. When Fail ends
// the task, undo frees that work, the way Proxmox frees the target of a
// copy whose import fails. undo runs with state.mu held. Stop and an
// AsFailedTask fault leave the work behind.
func (s *clusterState) startTaskWithUndo(ctx context.Context, node, typ, id string, apply func() error, undo func()) string {
	apply = taskFault(ctx, apply)

	s.mu.Lock()
	upid, startTime := newUPID(s, node, typ, id)
	ts := &taskState{
		upid:      upid,
		node:      node,
		typ:       typ,
		id:        id,
		user:      fakeTaskUser,
		running:   true,
		startTime: startTime,
		undo:      undo,
	}

	// A manual task is staged before it is listed, so a Complete racing
	// this request finds its apply. An instant task is claimed before it
	// is listed, so a Fail racing this request cannot end it first.
	manual := s.manual
	if manual {
		ts.apply = apply
	} else {
		ts.ending = true
	}

	s.tasks[upid] = ts
	s.mu.Unlock()

	if manual {
		return upid
	}

	finishTask(s, ts, apply(), false)

	return upid
}

// claimTask marks a running task as ending and reports whether this
// caller claimed it. Only the first of Complete, Fail and Stop to claim a
// task ends it and decides its outcome; a later one changes nothing.
func claimTask(s *clusterState, ts *taskState) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !ts.running || ts.ending {
		return false
	}

	ts.ending = true

	return true
}

// finishTask records the outcome of a task its caller has claimed (see
// claimTask) and clears its running flag. When undo is set, it also runs
// the task's undo in the same critical section, so the task never reports
// failed while its work still shows. Called synchronously by startTask
// (instant mode), or by TaskController.Complete, TaskController.Fail or
// handleTaskStop (manual mode).
func finishTask(s *clusterState, ts *taskState, err error, undo bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if undo && ts.undo != nil {
		ts.undo()
	}

	ts.running = false
	ts.endTime = time.Now().Unix()
	ts.apply = nil
	ts.undo = nil

	if err != nil {
		ts.ok = false
		ts.errMsg = err.Error()
	} else {
		ts.ok = true
	}
}

// TaskController drives the async task engine under WithManualTasks,
// returned by Cluster.Tasks.
type TaskController struct {
	state *clusterState
}

// Complete applies a manual-mode task's staged mutation and flips it to
// StateStopped/"OK". A no-op if upid is unknown, already finished, or
// already claimed by a racing Complete, Fail or Stop.
func (tc *TaskController) Complete(upid string) {
	tc.state.mu.Lock()
	ts := tc.state.tasks[upid]
	var apply func() error
	if ts != nil && ts.running && !ts.ending && ts.apply != nil {
		apply = ts.apply
		ts.ending = true
	}
	tc.state.mu.Unlock()

	if apply == nil {
		return
	}

	finishTask(tc.state, ts, apply(), false)
}

// Running returns the UPIDs of every task still running, oldest first —
// under WithManualTasks, the tasks a test has yet to Complete or Fail. A
// UPID names its task's type (e.g. "qmclone", "imgcopy") as its sixth
// ":"-separated field.
func (tc *TaskController) Running() []string {
	tc.state.mu.Lock()
	defer tc.state.mu.Unlock()

	running := []*taskState{}
	for _, ts := range tc.state.tasks {
		if ts.running {
			running = append(running, ts)
		}
	}

	slices.SortFunc(running, func(a, b *taskState) int { return cmp.Compare(a.upid, b.upid) })

	upids := make([]string, len(running))
	for i, ts := range running {
		upids[i] = ts.upid
	}

	return upids
}

// Fail discards a manual-mode task's staged mutation, frees any work it
// already made visible (see startTaskWithUndo) and flips it to
// StateStopped with ExitStatus set to message. A no-op if upid is
// unknown, already finished, or already claimed by a racing Complete or
// Stop.
func (tc *TaskController) Fail(upid, message string) {
	tc.state.mu.Lock()
	ts := tc.state.tasks[upid]
	tc.state.mu.Unlock()

	if ts == nil {
		return
	}

	if !claimTask(tc.state, ts) {
		return
	}

	finishTask(tc.state, ts, fmt.Errorf("%s", message), true)
}
