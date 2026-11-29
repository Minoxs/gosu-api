package gosu

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

// roundTripFunc serves a canned response for any request, recording the call count, the
// last URL, and the last request headers so tests can assert what was requested.
type roundTripFunc struct {
	body       string
	status     int
	calls      int
	lastURL    string
	lastHeader http.Header
}

func (f *roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	f.calls++
	f.lastURL = req.URL.String()
	f.lastHeader = req.Header.Clone()
	status := f.status
	if status == 0 {
		status = 200
	}
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Body:       io.NopCloser(strings.NewReader(f.body)),
		Header:     make(http.Header),
	}, nil
}

// failRoundTrip fails the test if any request is made through it.
type failRoundTrip struct{ t *testing.T }

func (f failRoundTrip) RoundTrip(*http.Request) (*http.Response, error) {
	f.t.Fatal("unexpected API request")
	return nil, errors.New("unreachable")
}

func clientWith(rt http.RoundTripper) *Client {
	return &Client{http: &http.Client{Transport: rt}}
}

func resourceClientWith(rt http.RoundTripper) *ResourceClient {
	return &ResourceClient{Client: clientWith(rt)}
}

func manyIDs(n int) []int64 {
	ids := make([]int64, n)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	return ids
}

func TestBulkIDsURLRepeatsParam(t *testing.T) {
	got := bulkIDsURL("users", []int64{7, 42})
	if !strings.Contains(got, "ids%5B%5D=7") || !strings.Contains(got, "ids%5B%5D=42") {
		t.Fatalf("url %q missing repeated ids[] params", got)
	}
}

func TestGetUsersRejectsTooManyIDs(t *testing.T) {
	c := clientWith(failRoundTrip{t})
	if _, err := c.GetUsers(manyIDs(maxBulkIDs + 1)); !errors.Is(err, ErrTooManyIDs) {
		t.Fatalf("err = %v, want ErrTooManyIDs", err)
	}
}

func TestGetUsersEmptySkipsRequest(t *testing.T) {
	c := clientWith(failRoundTrip{t})
	got, err := c.GetUsers(nil)
	if err != nil || got != nil {
		t.Fatalf("GetUsers(nil) = %v, %v; want nil, nil", got, err)
	}
}

func TestGetUsersDecodesRulesetStats(t *testing.T) {
	rt := &roundTripFunc{body: `{"users":[{"id":9,"username":"a","statistics_rulesets":{"osu":{"pp":1234.5,"global_rank":10}}}]}`}
	got, err := clientWith(rt).GetUsers([]int64{9})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d profiles, want 1", len(got))
	}
	var stats = got[0].StatisticsRulesets.Osu
	if stats.PP != 1234.5 {
		t.Fatalf("PP = %v, want 1234.5", stats.PP)
	}
	if stats.GlobalRank == nil || *stats.GlobalRank != 10 {
		t.Fatalf("GlobalRank = %v, want 10", stats.GlobalRank)
	}
}

func TestGetBeatmapsRejectsTooManyIDs(t *testing.T) {
	c := clientWith(failRoundTrip{t})
	if _, err := c.GetBeatmaps(manyIDs(maxBulkIDs + 1)); !errors.Is(err, ErrTooManyIDs) {
		t.Fatalf("err = %v, want ErrTooManyIDs", err)
	}
}

func TestGetBeatmapsEmptySkipsRequest(t *testing.T) {
	c := clientWith(failRoundTrip{t})
	got, err := c.GetBeatmaps(nil)
	if err != nil || got != nil {
		t.Fatalf("GetBeatmaps(nil) = %v, %v; want nil, nil", got, err)
	}
}

func TestGetBeatmapsDecodesSet(t *testing.T) {
	rt := &roundTripFunc{body: `{"beatmaps":[{"id":5,"max_combo":600,"beatmapset":{"id":3,"title":"t"}}]}`}
	got, err := clientWith(rt).GetBeatmaps([]int64{5})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != 5 || got[0].MaxCombo != 600 {
		t.Fatalf("beatmap = %+v, want id 5 max_combo 600", got)
	}
	if got[0].Beatmapset.ID != 3 || got[0].Beatmapset.Title != "t" {
		t.Fatalf("set = %+v, want id 3 title t", got[0].Beatmapset)
	}
}

func TestGetBeatmapsDecodesFullMetadata(t *testing.T) {
	rt := &roundTripFunc{body: `{"beatmaps":[{"id":5,"bpm":222.5,"total_length":90,"hit_length":80,"checksum":"abc",
		"last_updated":"2024-01-02T03:04:05Z","deleted_at":null,
		"beatmapset":{"id":3,"status":"ranked","title_unicode":"t2","user_id":7,"track_id":null}}]}`}
	got, err := clientWith(rt).GetBeatmaps([]int64{5})
	if err != nil {
		t.Fatal(err)
	}
	bm := got[0]
	if bm.BPM == nil || *bm.BPM != 222.5 || bm.TotalLength != 90 || bm.HitLength != 80 {
		t.Fatalf("beatmap = %+v", bm.BeatmapExtended)
	}
	if bm.Checksum == nil || *bm.Checksum != "abc" {
		t.Fatalf("checksum = %v", bm.Checksum)
	}
	if bm.LastUpdated.IsZero() || bm.DeletedAt != nil {
		t.Fatalf("timestamps = %v, %v", bm.LastUpdated, bm.DeletedAt)
	}
	if bm.Beatmapset.Status != StatusRanked || bm.Beatmapset.TitleUnicode != "t2" || bm.Beatmapset.UserID != 7 {
		t.Fatalf("set = %+v", bm.Beatmapset)
	}
}

func TestGetBeatmapsKeepsNullableFieldsNull(t *testing.T) {
	rt := &roundTripFunc{body: `{"beatmaps":[{"id":5,"bpm":null,"checksum":null,"beatmapset":{"id":3}}]}`}
	got, err := clientWith(rt).GetBeatmaps([]int64{5})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].BPM != nil || got[0].Checksum != nil {
		t.Fatalf("bpm %v checksum %v, want nil", got[0].BPM, got[0].Checksum)
	}
}

func TestGetBeatmapAttributesPostsMods(t *testing.T) {
	var body string
	rt := &bodyRecorder{respond: &roundTripFunc{body: `{"attributes":{"star_rating":7.25,"max_combo":900}}`}, body: &body}
	got, err := clientWith(rt).GetBeatmapAttributes(5, []string{"DT", "HR"})
	if err != nil {
		t.Fatal(err)
	}
	if got.StarRating != 7.25 || got.MaxCombo != 900 {
		t.Fatalf("attributes = %+v", got)
	}
	if !strings.HasSuffix(rt.respond.lastURL, "beatmaps/5/attributes") {
		t.Fatalf("url = %q", rt.respond.lastURL)
	}
	if rt.method != http.MethodPost || rt.respond.lastHeader.Get("Content-Type") != "application/json" {
		t.Fatalf("method %q header %v", rt.method, rt.respond.lastHeader)
	}
	if body != `{"mods":["DT","HR"]}` {
		t.Fatalf("body = %s", body)
	}
}

func TestGetBeatmapAttributesDecodesEveryField(t *testing.T) {
	rt := &roundTripFunc{body: `{"attributes":{"star_rating":9.76865005493164,"max_combo":2385,` +
		`"aim_difficulty":3.6068999767303467,"aim_difficult_slider_count":187.80999755859375,` +
		`"speed_difficulty":4.014210224151611,"speed_note_count":1326.43994140625,` +
		`"slider_factor":0.9846739768981934,"aim_difficult_strain_count":321.60400390625,` +
		`"speed_difficult_strain_count":729.8049926757812}}`}
	got, err := clientWith(rt).GetBeatmapAttributes(129891, []string{"FL"})
	if err != nil {
		t.Fatal(err)
	}
	want := DifficultyAttributes{
		StarRating: 9.76865005493164, MaxCombo: 2385, AimDifficulty: 3.6068999767303467,
		AimDifficultSliderCount: 187.80999755859375, SpeedDifficulty: 4.014210224151611,
		SpeedNoteCount: 1326.43994140625, SliderFactor: 0.9846739768981934,
		AimDifficultStrainCount: 321.60400390625, SpeedDifficultStrainCount: 729.8049926757812,
	}
	if got != want {
		t.Fatalf("attributes = %+v", got)
	}
}

func TestGetBeatmapAttributesNotFound(t *testing.T) {
	rt := &roundTripFunc{status: 404}
	_, err := clientWith(rt).GetBeatmapAttributes(5, nil)
	var status *StatusError
	if !errors.As(err, &status) || status.Code != 404 {
		t.Fatalf("err = %v, want a 404 StatusError", err)
	}
}

// bodyRecorder captures the request body and method before delegating the response.
type bodyRecorder struct {
	respond *roundTripFunc
	body    *string
	method  string
}

func (b *bodyRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	raw, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	*b.body = string(raw)
	b.method = req.Method
	return b.respond.RoundTrip(req)
}

func TestGetBeatmapsKeepsNullSetNil(t *testing.T) {
	rt := &roundTripFunc{body: `{"beatmaps":[{"id":5,"beatmapset":null}]}`}
	got, err := clientWith(rt).GetBeatmaps([]int64{5})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Beatmapset != nil {
		t.Fatalf("set = %+v, want nil", got[0].Beatmapset)
	}
}

func TestGetBeatmapDecodesMaxCombo(t *testing.T) {
	rt := &roundTripFunc{body: `{"id":5,"max_combo":600,"beatmapset":{"id":3}}`}
	got, err := clientWith(rt).GetBeatmap(5)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != 5 || got.MaxCombo != 600 || got.Beatmapset.ID != 3 {
		t.Fatalf("beatmap = %+v", got)
	}
}

func TestGetBeatmapScoresDecodesScores(t *testing.T) {
	rt := &roundTripFunc{body: `{"scores":[{"id":9,"beatmap_id":5,"pp":12.5}]}`}
	got, err := clientWith(rt).GetBeatmapScores(1, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != 9 || got[0].PP != 12.5 {
		t.Fatalf("scores = %+v", got)
	}
}

func TestGetOwnUserHitsMeEndpoint(t *testing.T) {
	rt := &roundTripFunc{body: `{"id":5,"username":"me"}`}
	user, err := resourceClientWith(rt).GetOwnUser()
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != 5 {
		t.Errorf("id = %d, want 5", user.ID)
	}
	if !strings.HasSuffix(rt.lastURL, "me/osu") {
		t.Errorf("requested %s, want me/osu", rt.lastURL)
	}
}

func TestGetRecentScoresHitsRecentPath(t *testing.T) {
	rt := &roundTripFunc{body: `[{"id":9,"beatmap":{"id":3}}]`}
	got, err := clientWith(rt).GetRecentScores(7, 50, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != 9 || got[0].Beatmap.ID != 3 {
		t.Fatalf("scores = %+v, want one score id 9 on beatmap 3", got)
	}
	if !strings.Contains(rt.lastURL, "users/7/scores/recent") {
		t.Errorf("requested %s, want users/7/scores/recent", rt.lastURL)
	}
}

func TestGetBestScoresHitsBestPath(t *testing.T) {
	rt := &roundTripFunc{body: `[]`}
	if _, err := clientWith(rt).GetBestScores(7, 50, 10); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"users/7/scores/best", "mode=osu", "limit=50", "offset=10"} {
		if !strings.Contains(rt.lastURL, want) {
			t.Errorf("requested %s, want it to contain %s", rt.lastURL, want)
		}
	}
}

func TestGetBestScoresDecodesWeight(t *testing.T) {
	rt := &roundTripFunc{body: `[{"id":9,"pp":200,"weight":{"percentage":95,"pp":190}}]`}
	got, err := clientWith(rt).GetBestScores(7, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("scores = %+v, want one", got)
	}
	if got[0].PP != 200 {
		t.Errorf("pp = %v, want 200", got[0].PP)
	}
	if got[0].Weight.Percentage != 95 || got[0].Weight.PP != 190 {
		t.Errorf("weight = %+v, want percentage 95 pp 190", got[0].Weight)
	}
}

func TestGetUserScoresNotFound(t *testing.T) {
	rt := &roundTripFunc{status: 404}
	if _, err := clientWith(rt).GetBestScores(7, 1, 0); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("err = %v, want ErrUserNotFound", err)
	}
}
