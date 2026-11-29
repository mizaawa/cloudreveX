package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"
)

func TestFrontendAssetRevalidationUsesContent(t *testing.T) {
	timestamp := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	files := fstest.MapFS{"sw.js": {Data: []byte("old"), ModTime: timestamp}}
	request := func(etag string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/sw.js", nil)
		req.Header.Set("If-Modified-Since", timestamp.Format(http.TimeFormat))
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		w := httptest.NewRecorder()
		serveMutableFrontendAsset(w, req, http.FS(files))
		return w
	}
	old := request("")
	tag := old.Header().Get("ETag")
	if old.Code != 200 || tag == "" {
		t.Fatalf("initial response = %d, ETag %q", old.Code, tag)
	}
	if same := request(tag); same.Code != 304 || same.Body.Len() != 0 {
		t.Fatalf("unchanged response = %d", same.Code)
	}
	files["sw.js"].Data = []byte("new")
	for _, validator := range []string{"", tag} {
		w := request(validator)
		if w.Code != 200 || w.Header().Get("ETag") == tag || w.Body.String() != "new" {
			t.Fatalf("rebuilt response = %d, %q", w.Code, w.Body.String())
		}
	}
}
