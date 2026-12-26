package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestPostmortemListWalksEveryPage(t *testing.T) {
	api := newFakeAPI(t)
	api.OnRequest("GET", "/api/organizations/1/postmortems", func(r *http.Request) (int, any) {
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		n := postmortemPageSize
		if offset > 0 {
			n = 1
		}
		items := make([]map[string]any, n)
		for i := range items {
			items[i] = map[string]any{"id": offset + i + 1, "title": "Outage", "status": "published"}
		}
		return 200, map[string]any{"total": 201, "postmortems": items}
	})
	out := runCLIOut(t, "--org", "1", "-q", "postmortem", "list", "--status", "published")
	if got := len(strings.Fields(out)); got != 201 {
		t.Fatalf("got %d ids, want 201", got)
	}
	if got := api.query("GET", "/api/organizations/1/postmortems").Get("status"); got != "published" {
		t.Fatalf("status = %q", got)
	}
}

func TestPostmortemExportWritesTheFile(t *testing.T) {
	const pdf = "%PDF-1.7 \xff\x00 body"
	newFakeAPI(t)
	var query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Path + "?" + r.URL.RawQuery
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write([]byte(pdf))
	}))
	defer srv.Close()
	t.Setenv("SYSCHECKS_API_URL", srv.URL)

	file := filepath.Join(t.TempDir(), "postmortem.pdf")
	runCLIOut(t, "--org", "1", "postmortem", "export", "8", "--as", "pdf", "--audience", "customer", "--file", file)
	got, err := os.ReadFile(file)
	if err != nil || string(got) != pdf {
		t.Fatalf("file = %q, %v", got, err)
	}
	if query != "/api/organizations/1/postmortems/8/export?audience=customer&format=pdf" &&
		query != "/api/organizations/1/postmortems/8/export?format=pdf&audience=customer" {
		t.Fatalf("request = %q", query)
	}
	if out := runCLIOut(t, "--org", "1", "postmortem", "export", "8"); out != pdf {
		t.Fatalf("stdout = %q", out)
	}
}

func TestPostmortemRejectsUnknownChoices(t *testing.T) {
	newFakeAPI(t)
	for _, args := range [][]string{
		{"postmortem", "list", "--status", "open"},
		{"postmortem", "export", "8", "--as", "docx"},
		{"postmortem", "export", "8", "--audience", "public"},
		{"postmortem", "export", "8", "--as", ""},
		{"postmortem", "get", "eight"},
		{"postmortem", "publish", "8"},
		{"action-item", "list", "--status", "closed"},
		{"action-item", "jira", "9"},
	} {
		if err := runCLIErr(t, append([]string{"--org", "1"}, args...)...); err == nil {
			t.Errorf("%v: no error", args)
		}
	}
}

func TestPostmortemPublishAndUnpublish(t *testing.T) {
	const path = "/api/organizations/1/postmortems/8/status-pages/3"
	api := newFakeAPI(t)
	var body map[string]any
	api.OnRequest("PUT", path, func(r *http.Request) (int, any) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		return 200, map[string]any{"status_page_id": 3}
	})
	api.On("DELETE", path, 204, nil)

	runCLIOut(t, "--org", "1", "postmortem", "publish", "8", "--status-page", "3")
	if body["notify_subscribers"] != false {
		t.Fatalf("subscribers are told without the flag: %v", body)
	}
	runCLIOut(t, "--org", "1", "postmortem", "publish", "8", "--status-page", "3", "--notify-subscribers")
	if body["notify_subscribers"] != true {
		t.Fatalf("body = %v", body)
	}
	runCLIOut(t, "--org", "1", "postmortem", "unpublish", "8", "--status-page", "3")
	if !api.seenMethods()["DELETE"] {
		t.Fatal("no DELETE request")
	}
}

func TestActionItemListAndJira(t *testing.T) {
	api := newFakeAPI(t)
	api.On("GET", "/api/organizations/1/action-items", 200, map[string]any{
		"items": []map[string]any{{"id": 9, "text": "Add a timeout", "status": "open"}},
	})
	var body map[string]any
	api.OnRequest("POST", "/api/organizations/1/action-items/9/jira", func(r *http.Request) (int, any) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		return 200, map[string]any{"jira_key": "OPS-12", "jira_url": "https://example.atlassian.net/browse/OPS-12"}
	})

	if out := runCLIOut(t, "--org", "1", "action-item", "list", "--postmortem", "8"); !strings.Contains(out, "Add a timeout") {
		t.Fatalf("list = %q", out)
	}
	if got := api.query("GET", "/api/organizations/1/action-items").Get("postmortem_id"); got != "8" {
		t.Fatalf("postmortem_id = %q", got)
	}
	if out := runCLIOut(t, "--org", "1", "action-item", "jira", "9", "--channel", "4"); !strings.Contains(out, "OPS-12") {
		t.Fatalf("jira = %q", out)
	}
	if body["channel_id"] != float64(4) {
		t.Fatalf("body = %v", body)
	}
}
