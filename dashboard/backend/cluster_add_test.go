package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// #740: a member the add would refuse before touching anything - here a
// node of another image - is refused by the request itself (409), and
// the refusal isn't left as the cluster's error and problem: the cluster
// is as it was. Before, the add ran as a background job whose failure
// stayed the cluster's only problem until its next operation.
func TestClusterAddRefusedByTheRequest(t *testing.T) {
	a, f, nodes := clusterApp(t, "lb-1", "lb-2", "lb-3")
	c := newCluster(t, a, nodes, "lb-1", "lb-2")
	ctx := context.Background()
	if err := a.clusters.Create(ctx, c.ID, "lb-1", "admin"); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.nodes["lb-3"].schematic = "s2"
	f.mu.Unlock()
	add := clusterMemberRequest{NodeID: nodes["lb-3"].ID, Name: "lb-3", Address: "10.0.0.3"}
	rec := call(t, a.handleClusterMemberAdd, "POST", "/api/clusters/"+c.ID+"/members", "POST /api/clusters/{id}/members", add)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "runs another image") {
		t.Fatalf("a node of another image: %d %s", rec.Code, rec.Body)
	}
	if a.clusters.isBusy(c.ID) {
		t.Error("a job started for a refused add")
	}
	rec = call(t, a.handleCluster, "GET", "/api/clusters/"+c.ID, "GET /api/clusters/{id}", nil)
	var v clusterView
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if v.Error != "" || len(v.Problems) != 0 || len(v.Members) != 2 {
		t.Errorf("the cluster after the refusal: error %q, problems %q, %d members", v.Error, v.Problems, len(v.Members))
	}

	// The same image: accepted, joined by the job.
	f.mu.Lock()
	f.nodes["lb-3"].schematic = "s1"
	f.mu.Unlock()
	rec = call(t, a.handleClusterMemberAdd, "POST", "/api/clusters/"+c.ID+"/members", "POST /api/clusters/{id}/members", add)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("a node of the same image: %d %s", rec.Code, rec.Body)
	}
	deadline := time.Now().Add(10 * time.Second)
	for a.clusters.isBusy(c.ID) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	cur, _ := a.clusters.Store.Get(c.ID)
	if cur.Member("lb-3") == nil || cur.Error != "" {
		t.Errorf("lb-3 not added: %+v, error %q", cur.Members, cur.Error)
	}
}
