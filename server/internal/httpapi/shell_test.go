package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"tide/internal/config"
	"tide/internal/store"
)

// Link previews need an absolute og:image, and the SPA's build doesn't know
// its origin: tide rewrites the shell's tag to TIDE_BASE_URL when it starts.
// The shell here is the real web/src/app.html, so this fails if the tag
// tide looks for changes there.
func TestTheShellsLinkPreviewImageIsAbsolute(t *testing.T) {
	shell, err := os.ReadFile("../../../web/src/app.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(shell), ogImageTag) {
		t.Fatalf("web/src/app.html no longer contains %s: update ogImageTag with it", ogImageTag)
	}
	png := []byte("\x89PNG\r\n\x1a\n")
	web := fstest.MapFS{
		"index.html": {Data: shell},
		"og.png":     {Data: png},
	}
	db, _ := openStore(t)
	handler, background, err := New(config.Config{
		BaseURL: "https://meet.example.com/", SessionSecret: "test-session-secret",
		LiveKitURL: "ws://livekit.example", LiveKitAPIKey: "devkey",
		LiveKitAPISecret: "test-livekit-secret-with-enough-bytes",
	}, web, db, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = background.Close() })

	want := `<meta property="og:image" content="https://meet.example.com/og.png" />`
	for _, path := range []string{"/", "/index.html", "/m/abc-defg-hij"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		body := response.Body.String()
		if response.Code != http.StatusOK || !strings.Contains(body, want) || strings.Contains(body, ogImageTag) {
			t.Errorf("GET %s = %d, want the shell with %s:\n%s", path, response.Code, want, body)
		}
	}

	// The image itself is a PNG, not the SPA's fallback page.
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/og.png", nil))
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "image/png" || response.Body.String() != string(png) {
		t.Errorf("GET /og.png = %d %s, want the PNG", response.Code, response.Header().Get("Content-Type"))
	}
}

// A meeting link's preview names its room. A room that isn't there, or a
// client over the limit, gets the generic preview, never a missing room.
func TestAMeetingLinksPreviewNamesItsRoom(t *testing.T) {
	shell, err := os.ReadFile("../../../web/src/app.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{shellTitle, shellOGTitle, shellDescription, shellOGDescription} {
		if !strings.Contains(string(shell), tag) {
			t.Fatalf("web/src/app.html no longer contains %s: update the shell's tags with it", tag)
		}
	}
	roomPage, err := os.ReadFile("../../../web/src/routes/rooms/[slug]/+page.svelte")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(roomPage), "'"+meetingDescription+"'") {
		t.Fatalf("the room page's link preview no longer says %q", meetingDescription)
	}
	stopped := time.Now()
	limiterClock = func() time.Time { return stopped }
	t.Cleanup(func() { limiterClock = time.Now })
	db, _ := openStore(t)
	if err := db.CreateRoom(context.Background(), store.Room{
		ID: "room-1", Slug: "design-review", Name: `Design "review" <& co>`, OwnerSub: "host", CreatedAt: 1,
	}); err != nil {
		t.Fatal(err)
	}
	handler, background, err := New(config.Config{
		BaseURL: "https://meet.example.com", SessionSecret: "test-session-secret",
		LiveKitURL: "ws://livekit.example", LiveKitAPIKey: "devkey",
		LiveKitAPISecret: "test-livekit-secret-with-enough-bytes", JoinRateLimit: 2,
	}, fstest.MapFS{"index.html": {Data: shell}}, db, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = background.Close() })
	get := func(path string) string {
		t.Helper()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want the shell", path, response.Code)
		}
		return response.Body.String()
	}

	body := get("/m/design-review")
	for _, want := range []string{
		`<title>Design &#34;review&#34; &lt;&amp; co&gt; · tide</title>`,
		`<meta property="og:title" content="Design &#34;review&#34; &lt;&amp; co&gt;" />`,
		`<meta name="description" content="Video meeting on tide. Join from your browser." />`,
		`<meta property="og:description" content="Video meeting on tide. Join from your browser." />`,
		`<meta property="og:image" content="https://meet.example.com/og.png" />`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET /m/design-review lacks %s:\n%s", want, body)
		}
	}
	// The second request spends the last token, and the third finds none.
	for _, path := range []string{"/m/no-such-room", "/m/design-review", "/"} {
		if body := get(path); !strings.Contains(body, shellTitle) || !strings.Contains(body, shellOGDescription) {
			t.Errorf("GET %s, want the generic preview:\n%s", path, body)
		}
	}
}
