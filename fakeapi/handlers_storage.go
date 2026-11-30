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
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sergelogvinov/go-proxmox-rest/nodes/storage"
)

// handleStorageList backs GET /nodes/{node}/storage.
func handleStorageList(w http.ResponseWriter, r *http.Request, n *nodeState) {
	n.cs.mu.Lock()
	defer n.cs.mu.Unlock()

	var want []string
	if c := r.URL.Query().Get("content"); c != "" {
		want = strings.Split(c, ",")
	}

	list := make([]storage.Storage, 0, len(n.storages))
	for _, id := range sortedStorageIDs(n) {
		st := n.storages[id]
		if !acceptsContent(st, want) {
			continue
		}

		list = append(list, storageView(st, true))
	}

	writeData(w, list)
}

// handleStorageStatus backs GET /nodes/{node}/storage/{storage}/status.
// The response omits the storage id, matching storage.Client.Status's
// doc comment ("it's already the URL path segment").
func handleStorageStatus(w http.ResponseWriter, r *http.Request, n *nodeState) {
	id := r.PathValue("storage")

	n.cs.mu.Lock()
	defer n.cs.mu.Unlock()

	st := n.storages[id]
	if st == nil {
		notFound(w, "storage")
		return
	}

	writeData(w, storageView(st, false))
}

// acceptsContent reports whether st accepts every content type in want.
func acceptsContent(st *storageState, want []string) bool {
	if len(st.contentTypes) == 0 {
		return true
	}

	for _, c := range want {
		if !slices.Contains(st.contentTypes, c) {
			return false
		}
	}

	return true
}

func storageView(st *storageState, includeID bool) storage.Storage {
	s := storage.Storage{
		Type:           st.typ,
		Enabled:        true,
		Active:         true,
		TotalSpace:     st.total,
		UsedSpace:      st.used,
		AvailableSpace: st.avail,
	}
	if includeID {
		s.Storage = st.id
	}
	if st.total > 0 {
		s.UsedFraction = float64(st.used) / float64(st.total)
	}

	return s
}

// handleStorageContentCollection backs GET/POST
// /nodes/{node}/storage/{storage}/content — List and Create.
func handleStorageContentCollection(w http.ResponseWriter, r *http.Request, n *nodeState) {
	id := r.PathValue("storage")

	n.cs.mu.Lock()
	st := n.storages[id]
	n.cs.mu.Unlock()
	if st == nil {
		notFound(w, "storage")
		return
	}

	switch r.Method {
	case http.MethodGet:
		q := r.URL.Query()

		var vmidFilter int
		hasVMIDFilter := false
		if v := q.Get("vmid"); v != "" {
			if parsed, err := strconv.Atoi(v); err == nil {
				vmidFilter, hasVMIDFilter = parsed, true
			}
		}

		n.cs.mu.Lock()
		vols := make([]storage.Volume, 0, len(st.content))
		for _, v := range st.content {
			if hasVMIDFilter && v.VMID != vmidFilter {
				continue
			}
			vols = append(vols, v)
		}
		n.cs.mu.Unlock()

		writeData(w, vols)

	case http.MethodPost:
		q := r.URL.Query()
		filename := q.Get("filename")
		size := q.Get("size")
		if filename == "" || size == "" {
			writeError(w, http.StatusBadRequest, "parameter verification failed",
				map[string]string{"filename": "filename and size are required"})
			return
		}

		vmid, _ := strconv.Atoi(q.Get("vmid"))
		format := q.Get("format")
		if format == "" {
			format = "raw"
		}

		volid := id + ":" + filename
		vol := storage.Volume{
			VolID:  volid,
			VMID:   vmid,
			Format: format,
			Size:   sizeToBytes(size),
			CTime:  time.Now().Unix(),
		}

		n.cs.mu.Lock()
		st.content = append(st.content, vol)
		n.cs.mu.Unlock()

		writeData(w, volid)

	default:
		methodNotAllowed(w)
	}
}

// handleStorageContentItem backs GET/PUT/POST/DELETE
// /nodes/{node}/storage/{storage}/content/{volume} — Get, Update, Copy,
// and Delete. volume may be a bare volume name (resolved against
// storageID) or a full "storage:name" volume id, matching
// storage.Client.Content(storageID).Get's doc comment.
func handleStorageContentItem(w http.ResponseWriter, r *http.Request, n *nodeState) {
	id := r.PathValue("storage")
	volume := r.PathValue("volume")

	n.cs.mu.Lock()
	st := n.storages[id]
	n.cs.mu.Unlock()
	if st == nil {
		notFound(w, "storage")
		return
	}

	full := volume
	if !strings.Contains(volume, ":") {
		full = id + ":" + volume
	}

	switch r.Method {
	case http.MethodGet:
		n.cs.mu.Lock()
		idx := findVolume(st, full)
		var vol storage.Volume
		if idx >= 0 {
			vol = st.content[idx]
		}
		n.cs.mu.Unlock()

		if idx < 0 {
			notFound(w, "volume")
			return
		}
		writeData(w, vol)

	case http.MethodPut:
		q := r.URL.Query()
		notes, hasNotes := q["notes"]
		protected, hasProtected := q["protected"]

		n.cs.mu.Lock()
		idx := findVolume(st, full)
		if idx >= 0 {
			if hasNotes && len(notes) > 0 {
				st.content[idx].Notes = notes[0]
			}
			if hasProtected && len(protected) > 0 {
				st.content[idx].Protected = protected[0] == "1" || strings.EqualFold(protected[0], "true")
			}
		}
		n.cs.mu.Unlock()

		if idx < 0 {
			notFound(w, "volume")
			return
		}
		writeData(w, nil)

	case http.MethodPost:
		handleStorageContentCopy(w, r, n, id, st, full)

	case http.MethodDelete:
		n.cs.mu.Lock()
		idx := findVolume(st, full)
		manual := n.cs.manual
		if idx < 0 {
			n.cs.mu.Unlock()
			notFound(w, "volume")
			return
		}

		if !manual {
			removeVolume(st, full)
			n.cs.mu.Unlock()

			// Content().Delete is unconditional in real Proxmox too (see
			// docs/fakeapi.md §13) and completes synchronously in the
			// fake's default instant mode, so the UPID it returns is
			// empty. Under WithManualTasks it runs as a task instead (see
			// below), so a test can fail it via TaskController.Fail.
			writeData(w, "")
			return
		}
		n.cs.mu.Unlock()

		upid := n.cs.startTask(r.Context(), n.name, "imgdel", full, func() error {
			n.cs.mu.Lock()
			defer n.cs.mu.Unlock()

			removeVolume(st, full)

			return nil
		})

		writeData(w, upid)

	default:
		methodNotAllowed(w)
	}
}

// handleStorageContentCopy backs the POST case of handleStorageContentItem
// — Content().Copy. It copies the source volume (already resolved to its
// full "storage:name" id as full) to a new volume named by the "target"
// query parameter, on the same storage id but optionally a different node
// (the "target_node" query parameter). Like real Proxmox, the copy
// allocates its target first and lists it at the source's size while the
// task still writes it. Fail frees the target again. Stop and an
// AsFailedTask fault leave it behind, as a stopped or partly failed copy
// can on Proxmox. Deleting the target while the copy runs is allowed, as
// DELETE is unconditional (see docs/fakeapi.md §13); Fail then leaves alone
// any later volume that took the target's name.
func handleStorageContentCopy(w http.ResponseWriter, r *http.Request, n *nodeState, storageID string, st *storageState, full string) {
	q := r.URL.Query()

	target := q.Get("target")
	if target == "" {
		writeError(w, http.StatusBadRequest, "parameter verification failed", map[string]string{"target": "target is required"})
		return
	}

	targetNode := q.Get("target_node")
	if targetNode == "" {
		targetNode = n.name
	}

	n.cs.mu.Lock()
	idx := findVolume(st, full)
	var src storage.Volume
	if idx >= 0 {
		src = st.content[idx]
	}
	destNode, destNodeOK := n.cs.nodes[targetNode]
	var destSt *storageState
	if destNodeOK {
		destSt = destNode.storages[storageID]
	}
	n.cs.mu.Unlock()

	if idx < 0 {
		notFound(w, "volume")
		return
	}
	if !destNodeOK {
		notFound(w, "target node")
		return
	}
	if destSt == nil {
		notFound(w, "target storage")
		return
	}

	newVolID := storageID + ":" + target

	copyVol := src
	copyVol.VolID = newVolID
	copyVol.CTime = time.Now().Unix()

	mark := &copyTarget{volid: newVolID}

	n.cs.mu.Lock()
	dup := findVolume(destSt, newVolID) >= 0
	if !dup {
		destSt.content = append(destSt.content, copyVol)
		if destSt.copyTargets == nil {
			destSt.copyTargets = map[string]*copyTarget{}
		}
		destSt.copyTargets[newVolID] = mark
	}
	n.cs.mu.Unlock()
	if dup {
		writeError(w, http.StatusBadRequest, newVolID+" already exists", nil)
		return
	}

	// The target is already listed, so completing the copy changes nothing.
	upid := n.cs.startTaskWithUndo(r.Context(), n.name, "imgcopy", full, func() error {
		return nil
	}, func() {
		// Runs with state.mu held. Free the target only if it is still
		// the one this copy allocated.
		if destSt.copyTargets[newVolID] == mark {
			removeVolume(destSt, newVolID)
		}
	})

	writeData(w, upid)
}

// removeVolume drops the first volume named volid from st, with its copy
// mark (see storageState.copyTargets), and reports whether it found one.
// Must be called with state.mu held.
func removeVolume(st *storageState, volid string) bool {
	i := findVolume(st, volid)
	if i < 0 {
		return false
	}

	st.content = slices.Delete(st.content, i, i+1)
	delete(st.copyTargets, volid)

	return true
}

func findVolume(st *storageState, volid string) int {
	for i, v := range st.content {
		if v.VolID == volid {
			return i
		}
	}
	return -1
}

// uploadContentFormat is the volume format an upload of each content type
// is listed with.
var uploadContentFormat = map[string]string{
	"iso":    "iso",
	"vztmpl": "tzst",
	"import": "raw",
}

// handleStorageUpload backs POST /nodes/{node}/storage/{storage}/upload —
// Upload. The upload is a task that lists the file as
// "<storage>:<content>/<filename>" once it completes; the fake records only
// its size, not its bytes. Like real Proxmox it refuses to replace an
// existing file.
func handleStorageUpload(w http.ResponseWriter, r *http.Request, n *nodeState) {
	id := r.PathValue("storage")

	n.cs.mu.Lock()
	st := n.storages[id]
	n.cs.mu.Unlock()
	if st == nil {
		notFound(w, "storage")
		return
	}

	file, header, err := r.FormFile("filename")
	if err != nil {
		writeError(w, http.StatusBadRequest, "parameter verification failed", map[string]string{"filename": err.Error()})
		return
	}
	_ = file.Close()

	content := r.FormValue("content")
	format, ok := uploadContentFormat[content]
	if !ok {
		writeError(w, http.StatusBadRequest, "parameter verification failed", map[string]string{"content": "value '" + content + "' does not have a value in the enumeration 'iso, vztmpl, import'"})
		return
	}

	volid := id + ":" + content + "/" + header.Filename

	n.cs.mu.Lock()
	exists := findVolume(st, volid) >= 0
	n.cs.mu.Unlock()
	if exists {
		writeError(w, http.StatusBadRequest, "refusing to override existing file '"+header.Filename+"'", nil)
		return
	}

	upid := n.cs.startTask(r.Context(), n.name, "imgcopy", "", func() error {
		n.cs.mu.Lock()
		defer n.cs.mu.Unlock()

		st.content = append(st.content, storage.Volume{
			VolID:  volid,
			Format: format,
			Size:   header.Size,
			CTime:  time.Now().Unix(),
		})

		return nil
	})

	writeData(w, upid)
}
