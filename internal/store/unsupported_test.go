package store

import (
	"encoding/json"
	"testing"
)

// A node list of a newer NextBox: the kinds this version has nothing for
// are left out, with the chain through one and the places that named them.
func TestImportDropsUnsupported(t *testing.T) {
	raw := []byte(`{"nextId":20,"selectedId":3,
"groups":[{"id":1,"name":"g"}],
"profiles":[
 {"id":2,"groupId":1,"name":"ss","type":"shadowsocks","outbound":{"type":"shadowsocks","server":"1.2.3.4","server_port":8388,"method":"aes-128-gcm","password":"p"}},
 {"id":3,"groupId":1,"name":"mieru","type":"mieru","outbound":{"type":"mieru","server":"m.example.com","server_port":2012}},
 {"id":4,"groupId":1,"name":"juicity","type":"juicity","outbound":{"type":"juicity","server":"j.example.com","server_port":443}},
 {"id":5,"groupId":1,"name":"tt","type":"trusttunnel","outbound":{"type":"trusttunnel","server":"t.example.com","server_port":443}},
 {"id":6,"groupId":1,"name":"masque","type":"masque-client","outbound":{"type":"masque-client","server":"162.159.198.1","server_port":443}},
 {"id":7,"groupId":1,"name":"xhttp","type":"vless","outbound":{"type":"vless","server":"x.example.com","server_port":443,"uuid":"u","transport":{"type":"xhttp","path":"/x"}}},
 {"id":8,"groupId":1,"name":"enc","type":"vless","outbound":{"type":"vless","server":"e.example.com","server_port":443,"uuid":"u","encryption":"mlkem768x25519plus.native.0rtt.AAAA"}},
 {"id":9,"groupId":1,"name":"vless","type":"vless","outbound":{"type":"vless","server":"v.example.com","server_port":443,"uuid":"u","encryption":"none","transport":{"type":"ws","path":"/w"}}},
 {"id":10,"groupId":1,"name":"chain ok","type":"chain","chain":[2,9]},
 {"id":11,"groupId":1,"name":"chain gone","type":"chain","chain":[2,3]}
],
"policies":[{"id":12,"name":"p","match":"manual","mode":"select","members":[2,3,9],"selected":3,"pinned":4}]}`)

	sum, err := SummarizeData(raw)
	if err != nil || sum.Unsupported != 7 || sum.Nodes != 8 || sum.Chains != 2 {
		t.Fatalf("summary %+v %v, want 7 unsupported of 8 nodes and 2 chains", sum, err)
	}
	for _, replace := range []bool{true, false} {
		s, err := Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		m, err := s.ImportData(raw, replace)
		if err != nil {
			t.Fatal(err)
		}
		if len(m.Unsupported) != 7 {
			t.Errorf("replace %v: left out %v, want 7", replace, m.Unsupported)
		}
		names := map[string]bool{}
		for _, g := range s.Groups() {
			for _, p := range s.Profiles(g.ID) {
				names[p.Name] = true
			}
		}
		if len(names) != 3 || !names["ss"] || !names["vless"] || !names["chain ok"] {
			t.Errorf("replace %v: kept %v, want ss, vless and chain ok", replace, names)
		}
		pols := s.Policies()
		if len(pols) != 1 || len(pols[0].Members) != 2 || pols[0].Selected != 0 || pols[0].Pinned != 0 {
			b, _ := json.Marshal(pols)
			t.Errorf("replace %v: policy %s, want two members and nothing selected or pinned", replace, b)
		}
		if _, ok := m.Nodes[3]; ok {
			t.Errorf("replace %v: a node that was left out is in the ID map", replace)
		}
	}
	// a list this version can use whole is left as it is
	plain := []byte(`{"nextId":3,"groups":[{"id":1,"name":"g"}],"profiles":[{"id":2,"groupId":1,"name":"ss","type":"shadowsocks","outbound":{"type":"shadowsocks","server":"1.2.3.4","server_port":8388}}]}`)
	if sum, _ := SummarizeData(plain); sum.Unsupported != 0 || sum.Nodes != 1 {
		t.Errorf("plain list: %+v", sum)
	}
}
