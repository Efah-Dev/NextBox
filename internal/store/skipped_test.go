package store

import "testing"

// The parser's lines are grouped by reason, the commonest first; a line
// without a name keeps its text as the reason; nothing skipped is nil.
func TestSummariseSkipped(t *testing.T) {
	if SummariseSkipped(nil) != nil {
		t.Fatal("nothing skipped must be nil")
	}
	sum := SummariseSkipped([]string{
		"香港 01：XHTTP 是 Xray 专有的传输方式",
		"日本 02：VLESS 加密是 Xray 专有功能",
		"香港 03：XHTTP 是 Xray 专有的传输方式",
		"proxy-providers 超过 8 个，其余的没有下载",
	})
	if sum.Count != 4 || len(sum.Reasons) != 3 || sum.Reasons[0].Count != 2 || sum.Reasons[0].Reason != "XHTTP 是 Xray 专有的传输方式" {
		t.Fatalf("%+v", sum)
	}
	if sum.Items[0].Name != "香港 01" || sum.Items[3].Name != "" || sum.Items[3].Reason == "" {
		t.Fatalf("items: %+v", sum.Items)
	}
}

// A backup does not carry what the last update of a subscription skipped.
func TestExportLeavesSkippedOut(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	g, _ := s.AddGroup(Group{Name: "sub", URL: "https://example.com/sub"})
	g.Skipped = SummariseSkipped([]string{"a：b"})
	s.UpdateGroup(g)
	raw, err := s.ExportData()
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) == "" || containsSkipped(raw) {
		t.Fatalf("the backup carries the skipped list: %s", raw)
	}
	if got, _ := s.Group(g.ID); got.Skipped == nil {
		t.Fatal("exporting cleared the group's own list")
	}
}

func containsSkipped(raw []byte) bool {
	for i := 0; i+9 <= len(raw); i++ {
		if string(raw[i:i+9]) == `"skipped"` {
			return true
		}
	}
	return false
}
