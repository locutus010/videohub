package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/locutus010/videohub/internal/api"
	"github.com/locutus010/videohub/internal/auth"
	"github.com/locutus010/videohub/internal/db"
	"github.com/locutus010/videohub/internal/media"
	"github.com/locutus010/videohub/internal/scan"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type libEnv struct {
	h       http.Handler
	db      *db.DB
	cookie  *http.Cookie
	trigger chan struct{}
}

func newLibEnv(t *testing.T) *libEnv {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	require.NoError(t, err)
	t.Cleanup(func() { d.Close() })
	svc := &auth.Service{DB: d, Sleep: func(time.Duration) {}}
	trigger := make(chan struct{}, 1)
	h := api.NewRouter(api.Deps{Auth: svc, DB: d, Scanner: &scan.Scanner{DB: d}, ScanTrigger: trigger})
	require.Equal(t, 204, do(h, "POST", "/api/setup", `{"password":"geheim1"}`, nil).Code)
	login := do(h, "POST", "/api/login", `{"password":"geheim1"}`, nil)
	require.Equal(t, 204, login.Code)
	return &libEnv{h: h, db: d, cookie: login.Result().Cookies()[0], trigger: trigger}
}

func (e *libEnv) do(method, path, body string) (int, []byte) {
	rec := do(e.h, method, path, body, e.cookie)
	return rec.Code, rec.Body.Bytes()
}

func (e *libEnv) add(t *testing.T, root, rel string) int64 {
	t.Helper()
	v := &db.Video{Root: root, RelPath: rel, Fingerprint: root + rel, MTime: time.Unix(1700000000, 0),
		Info: media.Info{Duration: 60, Width: 3840, Height: 2160, VideoCodec: "hevc"}}
	require.NoError(t, e.db.InsertVideo(v))
	return v.ID
}

type node struct {
	Name, Root, Dir string
	Count           int
	Children        []node
}

func TestFoldersTree(t *testing.T) {
	e := newLibEnv(t)
	e.add(t, "Filme", "Urlaub/Sommer/x.mp4")
	e.add(t, "Filme", "top.mp4")
	code, body := e.do("GET", "/api/folders", "")
	require.Equal(t, 200, code)
	var tree []node
	require.NoError(t, json.Unmarshal(body, &tree))
	require.Len(t, tree, 1)
	assert.Equal(t, node{Name: "Filme", Root: "Filme", Dir: "", Count: 1, Children: tree[0].Children}, tree[0])
	require.Len(t, tree[0].Children, 1)
	urlaub := tree[0].Children[0]
	assert.Equal(t, "Urlaub", urlaub.Name)
	assert.Equal(t, "Urlaub", urlaub.Dir)
	assert.Equal(t, 0, urlaub.Count)
	require.Len(t, urlaub.Children, 1)
	sommer := urlaub.Children[0]
	assert.Equal(t, "Sommer", sommer.Name)
	assert.Equal(t, "Urlaub/Sommer", sommer.Dir)
	assert.Equal(t, 1, sommer.Count)
	assert.Contains(t, string(body), `"children":[]`)
}

func TestVideosPaging(t *testing.T) {
	e := newLibEnv(t)
	for i := 0; i < 130; i++ {
		e.add(t, "R", fmt.Sprintf("v%03d.mp4", i))
	}
	type page struct {
		Items []map[string]any
		Total int
	}
	get := func(q string) page {
		code, body := e.do("GET", "/api/videos"+q, "")
		require.Equal(t, 200, code)
		var p page
		require.NoError(t, json.Unmarshal(body, &p))
		return p
	}
	p := get("?limit=60")
	assert.Len(t, p.Items, 60)
	assert.Equal(t, 130, p.Total)
	assert.Len(t, get("").Items, 60, "Standardlimit 60")
	assert.Len(t, get("?offset=120&limit=60").Items, 10)
	assert.Len(t, get("?limit=5000").Items, 130, "höchstens 200")
	code, _ := e.do("GET", "/api/videos?limit=abc", "")
	assert.Equal(t, 400, code)

	item := p.Items[0]
	for _, k := range []string{"id", "root", "dir", "name", "size", "mtime", "duration", "width", "height",
		"videoCodec", "audioCodec", "container", "hdr", "is4k", "rating", "favorite", "position",
		"lastWatched", "watched", "tags", "previewState", "probeError"} {
		assert.Contains(t, item, k)
	}
	assert.Nil(t, item["lastWatched"])
	assert.Equal(t, true, item["is4k"])
	assert.Equal(t, []any{}, item["tags"])
}

func TestPatchAndTags(t *testing.T) {
	e := newLibEnv(t)
	id := e.add(t, "R", "a.mp4")
	path := fmt.Sprintf("/api/videos/%d", id)

	code, _ := e.do("PATCH", path, `{"rating":6}`)
	assert.Equal(t, 400, code)
	code, body := e.do("PATCH", path, `{"rating":3,"favorite":true}`)
	require.Equal(t, 200, code)
	var dto map[string]any
	require.NoError(t, json.Unmarshal(body, &dto))
	assert.EqualValues(t, 3, dto["rating"])
	assert.Equal(t, true, dto["favorite"])

	code, body = e.do("PUT", path+"/tags", `{"tags":[" Urlaub","urlaub","Strand"]}`)
	require.Equal(t, 200, code)
	require.NoError(t, json.Unmarshal(body, &dto))
	assert.Equal(t, []any{"Strand", "Urlaub"}, dto["tags"])

	// Suche folgt den Tags.
	_, body = e.do("GET", "/api/videos?q=strand", "")
	assert.Contains(t, string(body), `"total":1`)
	_, body = e.do("GET", "/api/tags", "")
	assert.JSONEq(t, `[{"name":"Strand","count":1},{"name":"Urlaub","count":1}]`, string(body))

	code, _ = e.do("POST", path+"/progress", `{"position":95,"duration":100}`)
	assert.Equal(t, 204, code)
	_, body = e.do("GET", path, "")
	require.NoError(t, json.Unmarshal(body, &dto))
	assert.Equal(t, true, dto["watched"])
	assert.NotNil(t, dto["lastWatched"])

	_, body = e.do("GET", "/api/videos?recent=1&sort=watched", "")
	assert.Contains(t, string(body), `"total":1`)
}

func TestUnknownVideo404(t *testing.T) {
	e := newLibEnv(t)
	for _, c := range [][3]string{
		{"GET", "/api/videos/999", ""},
		{"GET", "/api/videos/abc", ""},
		{"PATCH", "/api/videos/999", `{"rating":2}`},
		{"PUT", "/api/videos/999/tags", `{"tags":["a"]}`},
		{"POST", "/api/videos/999/progress", `{"position":1,"duration":2}`},
	} {
		code, _ := e.do(c[0], c[1], c[2])
		assert.Equal(t, 404, code, c[0]+" "+c[1])
	}
}

func TestLibraryNeedsSession(t *testing.T) {
	e := newLibEnv(t)
	for _, p := range []string{"/api/videos", "/api/folders", "/api/tags", "/api/status"} {
		assert.Equal(t, 401, do(e.h, "GET", p, "", nil).Code, p)
	}
	assert.Equal(t, 401, do(e.h, "POST", "/api/scan", "", nil).Code)
}

func TestStatusAndScanTrigger(t *testing.T) {
	e := newLibEnv(t)
	code, body := e.do("GET", "/api/status", "")
	require.Equal(t, 200, code)
	assert.JSONEq(t, `{"scan":{"running":false,"lastRun":null,"result":null},
		"previews":{"pending":0,"done":0,"failed":0},"gpu":false}`, string(body))

	code, _ = e.do("POST", "/api/scan", "")
	assert.Equal(t, 202, code)
	select {
	case <-e.trigger:
	default:
		t.Fatal("Scan-Auslöser nicht gesendet")
	}
	// Zweimal hintereinander blockiert nicht.
	e.do("POST", "/api/scan", "")
	code, _ = e.do("POST", "/api/scan", "")
	assert.Equal(t, 202, code)
}

func TestRecentDefaultsToLastWatchedDesc(t *testing.T) {
	e := newLibEnv(t)
	a := e.add(t, "R", "a.mp4")
	b := e.add(t, "R", "b.mp4")
	c := e.add(t, "R", "c.mp4")
	e.add(t, "R", "d.mp4") // nie angesehen
	require.NoError(t, e.db.SaveProgress(b, 10, 60, time.Unix(1900000000, 0)))
	require.NoError(t, e.db.SaveProgress(a, 10, 60, time.Unix(1900000100, 0)))
	require.NoError(t, e.db.SaveProgress(c, 10, 60, time.Unix(1900000200, 0)))
	ids := func(q string) []int64 {
		code, body := e.do("GET", "/api/videos"+q, "")
		require.Equal(t, 200, code)
		var p struct{ Items []struct{ ID int64 } }
		require.NoError(t, json.Unmarshal(body, &p))
		var out []int64
		for _, it := range p.Items {
			out = append(out, it.ID)
		}
		return out
	}
	assert.Equal(t, []int64{c, a, b}, ids("?recent=1"), "ohne Sortierung: zuletzt angesehen zuerst")
	assert.Equal(t, []int64{a, b, c}, ids("?recent=1&sort=name"), "ausdrückliche Sortierung gilt")
	assert.Equal(t, []int64{b, a, c}, ids("?recent=1&sort=watched&order=asc"))
}
