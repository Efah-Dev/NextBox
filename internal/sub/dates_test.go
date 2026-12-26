package sub

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestExpandDates(t *testing.T) {
	day := time.Date(2026, 3, 5, 12, 0, 0, 0, time.Local)
	for in, want := range map[string]string{
		"https://a.example/{yyyy}/{mm}/0-{yyyy}{mm}{dd}.yaml": "https://a.example/2026/03/0-20260305.yaml",
		"https://a.example/{yy}-{m}-{d}.txt":                  "https://a.example/26-3-5.txt",
		"https://a.example/mm/dd/yyyy?d=1":                    "https://a.example/mm/dd/yyyy?d=1",
		"https://a.example/{other}/{YYYY}":                    "https://a.example/{other}/{YYYY}",
	} {
		if got := ExpandDates(in, day); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

// Today's file is not there yet: yesterday's is read. Without a date in the
// link a 404 is a 404.
func TestDatedLinkFallsBackADay(t *testing.T) {
	var asked []string
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		if r.URL.Path != "/20260304.txt" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		io.WriteString(w, "trojan://pw@example.com:443#node\n")
	}))
	defer web.Close()
	now = func() time.Time { return time.Date(2026, 3, 5, 0, 30, 0, 0, time.Local) }
	defer func() { now = time.Now }()

	res, err := Fetch(context.Background(), web.URL+"/{yyyy}{mm}{dd}.txt", "ua", "")
	if err != nil || len(res.Nodes) != 1 {
		t.Fatalf("dated link: %v", err)
	}
	if strings.Join(asked, " ") != "/20260305.txt /20260304.txt" {
		t.Errorf("asked: %v", asked)
	}
	asked = nil
	_, err = Fetch(context.Background(), web.URL+"/plain.txt", "ua", "")
	var status *StatusError
	if !errors.As(err, &status) || status.Code != 404 || len(asked) != 1 {
		t.Errorf("plain link: %v, asked %v", err, asked)
	}
}

// Several links make one list; one that cannot be read is reported and left
// out, and only when none can be read is that an error.
func TestFetchLinks(t *testing.T) {
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a":
			io.WriteString(w, "trojan://pw@a1.example:443#a1\ntrojan://pw@a2.example:443#a2\n")
		case "/b":
			io.WriteString(w, "trojan://pw@b1.example:443#b1\n")
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer web.Close()
	fetch := func(u string) (*Result, error) { return Fetch(context.Background(), u, "ua", "") }

	res, how, err := FetchLinks([]string{web.URL + "/a", web.URL + "/gone", web.URL + "/b"}, fetch)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, n := range res.Nodes {
		names = append(names, n.Name)
	}
	if strings.Join(names, " ") != "a1 a2 b1" || len(res.Links) != 3 || res.Links[0] != 0 || res.Links[2] != 2 {
		t.Errorf("nodes %v from links %v", names, res.Links)
	}
	if how[0].Nodes != 2 || how[1].Err == nil || how[2].Nodes != 1 {
		t.Errorf("reports: %+v", how)
	}
	if _, _, err := FetchLinks([]string{web.URL + "/gone", web.URL + "/gone2"}, fetch); err == nil {
		t.Error("no link could be read: no error")
	}
	one, _, err := FetchLinks([]string{web.URL + "/a"}, fetch)
	if err != nil || one.Links != nil {
		t.Errorf("one link: %v, links %v", err, one.Links)
	}
}
