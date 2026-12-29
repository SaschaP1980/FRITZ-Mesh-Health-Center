package webui

import (
	"strings"
	"testing"
	"time"
)

func TestTopologyPreviewRejectsUnrootedAndCyclic(t *testing.T) {
	a, b := "dev-"+strings.Repeat("a", 24), "dev-"+strings.Repeat("b", 24)
	v := topologyPreview{Version: 1, MasterID: a, Revision: strings.Repeat("c", 32), RunID: strings.Repeat("d", 32), At: time.Now(), Nodes: []topologyPreviewNode{{ID: a, Name: "Master"}, {ID: b, Parent: a, Name: "AP"}}}
	if !validTopologyPreview(v) {
		t.Fatal("valid root rejected")
	}
	v.Nodes[1].Parent = b
	if validTopologyPreview(v) {
		t.Fatal("cycle accepted")
	}
	v.Nodes[1].Parent = ""
	if validTopologyPreview(v) {
		t.Fatal("unrooted accepted")
	}
}
