package evolution

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// SendTextLinkPreview setzt linkPreview, SendText nicht.
func TestSendTextLinkPreview(t *testing.T) {
	var got []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		_ = json.NewDecoder(r.Body).Decode(&m)
		got = append(got, m)
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	c := NewClient(srv.URL, "key", "zumba")
	if err := c.SendTextLinkPreview(context.Background(), "49170", "https://x.ngrok.app"); err != nil {
		t.Fatal(err)
	}
	if err := c.SendText(context.Background(), "49170", "hallo"); err != nil {
		t.Fatal(err)
	}
	if got[0]["linkPreview"] != true {
		t.Errorf("mit Vorschau: %v", got[0])
	}
	if _, ok := got[1]["linkPreview"]; ok {
		t.Errorf("ohne Vorschau darf linkPreview fehlen: %v", got[1])
	}
}
