package haproxy

import (
	"log"
	"os"
	"sort"
	"strings"
	"time"
)

// DefaultLearnWait bounds how long a reload waits for the running process
// to learn its stick tables: HAProxy's resync timeout is 5 s for the
// lesson from the process it replaced, then 5 s for one from a remote
// peer (PEER_RESYNC_TIMEOUT) - a process whose remote peers never answer
// has finished both after 10 s.
const DefaultLearnWait = 11 * time.Second

// learnStep is how often waitLearnt reads the section.
var learnStep = 100 * time.Millisecond

// waitLearnt waits, before a reload whose configuration shares tables in
// PeersSection, until the running HAProxy has learnt them - both of its
// resyncs finished, the flags ClusterStatus.tables_learnt reads -, or
// LearnWait has passed.
//
// A soft-stopped HAProxy teaches the process that replaces it only when
// its own resync is finished (src/peers.c __process_stopping_peer_sync,
// 3.4.7 and 3.4.9 alike); otherwise it exits at once. Reloaded earlier -
// within ~5 s of its start, or of a reload whose lesson didn't come -, the
// new process starts with empty tables, counts from zero under traffic,
// and its updates overwrite the other members' counters before a remote
// peer teaches it the same small values 5 s later: a key's count reset
// for good on every member. Reloads closer than 5 s apart kept doing it
// once one lesson was missed (#701, measured on the build box: 4 reloads
// 3 s apart from 4 s after a start reset both keys on both members at
// each one; the same reloads of a process that had learnt kept every
// count).
//
// The caller waits only for a process that can teach the next one: the
// same peer - the section's bind and local peer name unchanged (peersOf).
// A node joining or leaving a cluster moves between janusd's loopback
// section and the cluster's: the old process can't reach the new one,
// and waiting would only hold the join up (qemu-clusterctl-test's member
// replaced keeping its address waited 4.3 s for its standalone process,
// v2026.11.28's build). And it waits only when the running process
// shares every table the new configuration does: a finished lesson from
// it counts as the whole section's, the new process then never asks a
// remote peer, and a table the old one didn't have stays empty but for
// the updates that come after. A member that just joined runs the
// bootstrap configuration - no table - in the cluster's section until its
// version: waiting for that process made it teach the next one nothing
// for good ("lb-4 hasn't the stick table", the same build); not waiting,
// it exits untaught and the next process learns from the other members,
// as before #701's wait. Called with mu held; an unanswering stats
// socket doesn't wait.
func (m *Manager) waitLearnt(want []string) {
	if m.PeersSection == "" || len(want) == 0 {
		return
	}
	limit := m.LearnWait
	if limit <= 0 {
		limit = DefaultLearnWait
	}
	start := time.Now()
	for first := true; ; first = false {
		s, err := m.ShowPeersSection(m.PeersSection)
		if err != nil || s.Learnt {
			if waited := time.Since(start); s != nil && s.Learnt && waited >= learnStep {
				log.Printf("haproxy: reloading once the stick tables were learnt (%s)", waited.Round(100*time.Millisecond))
			}
			return
		}
		if first {
			if missing := missingTables(want, s.Peers); len(missing) > 0 {
				log.Printf("haproxy: reloading without waiting for the stick tables: the running process doesn't share %s - the new one learns them from its peers", strings.Join(missing, ", "))
				return
			}
		}
		if time.Since(start) >= limit {
			log.Printf("haproxy: reloading before the running process learnt its stick tables (%s): the new one may start without them", limit)
			return
		}
		time.Sleep(learnStep)
	}
}

// peersOf reads, in the configuration files of args (HAProxy's -f), the
// stick tables shared in peers section - a frontend's, backend's or
// listen's `stick-table ... peers <section>`, named after its proxy - and
// which peer of it the process is: the section's bind lines and the
// local peer's name (-L), "" when the section has no bind or a file can't
// be read. A `table` line of the section itself isn't looked for: Policy
// refuses a user's section of that name, and cluster's has none.
func peersOf(args []string, section string) (tables []string, peer string) {
	seen := map[string]bool{}
	var binds []string
	local := ""
	for i := 0; i+1 < len(args); i++ {
		switch args[i] {
		case "-L":
			local = args[i+1]
			continue
		case "-f":
		default:
			continue
		}
		data, err := os.ReadFile(args[i+1])
		if err != nil {
			return nil, ""
		}
		proxy, inSection := "", false
		for _, raw := range strings.Split(string(data), "\n") {
			fields := parseLine(raw)
			if len(fields) == 0 {
				continue
			}
			if sectionKeywords[fields[0]] {
				proxy, inSection = "", fields[0] == "peers" && len(fields) > 1 && fields[1] == section
				if (fields[0] == "frontend" || fields[0] == "backend" || fields[0] == "listen") && len(fields) > 1 {
					proxy = fields[1]
				}
				continue
			}
			if inSection && fields[0] == "bind" {
				binds = append(binds, strings.Join(fields, " "))
				continue
			}
			if proxy == "" || fields[0] != "stick-table" {
				continue
			}
			for j := 1; j+1 < len(fields); j++ {
				if fields[j] == "peers" && fields[j+1] == section {
					seen[proxy] = true
				}
			}
		}
	}
	for t := range seen {
		tables = append(tables, t)
	}
	sort.Strings(tables)
	if len(binds) > 0 {
		peer = strings.Join(binds, "\n") + "\n-L " + local
	}
	return tables, peer
}

// missingTables are the tables of want no peer of the running process's
// section shares.
func missingTables(want []string, peers []Peer) []string {
	have := map[string]bool{}
	for _, p := range peers {
		for _, t := range p.Tables {
			have[t.Name] = true
		}
	}
	var missing []string
	for _, t := range want {
		if !have[t] {
			missing = append(missing, t)
		}
	}
	return missing
}
