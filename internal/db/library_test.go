package db

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func addVideo(t *testing.T, d *DB, root, rel string) *Video {
	t.Helper()
	v := newVideo(root, rel, "fp-"+root+"/"+rel)
	require.NoError(t, d.InsertVideo(v))
	return v
}

func names(vs []Video) []string {
	var out []string
	for _, v := range vs {
		out = append(out, v.RelPath)
	}
	return out
}

func TestListByFolderNonRecursive(t *testing.T) {
	d := openTest(t)
	addVideo(t, d, "Filme", "a.mp4")
	addVideo(t, d, "Filme", "Urlaub/b.mp4")
	addVideo(t, d, "Serien", "c.mp4")

	got, total, err := d.ListVideos(Query{Root: "Filme", Dir: ""})
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Equal(t, []string{"a.mp4"}, names(got))

	got, _, err = d.ListVideos(Query{Root: "Filme", Dir: "Urlaub"})
	require.NoError(t, err)
	require.Equal(t, []string{"Urlaub/b.mp4"}, names(got))

	got, total, err = d.ListVideos(Query{})
	require.NoError(t, err)
	require.Equal(t, 3, total)
	require.Len(t, got, 3)
}

func TestSearchAcrossFolders(t *testing.T) {
	d := openTest(t)
	addVideo(t, d, "Filme", "Urlaub/strand 2024.mp4")
	addVideo(t, d, "Filme", "Urlaub/berg.mp4")
	tagged := addVideo(t, d, "Serien", "x.mp4")
	require.NoError(t, d.SetTags(tagged.ID, []string{"Sommerferien"}))

	got, total, err := d.ListVideos(Query{Text: "urlaub strand"})
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Equal(t, []string{"Urlaub/strand 2024.mp4"}, names(got))

	got, _, err = d.ListVideos(Query{Text: "sommerferien"})
	require.NoError(t, err)
	require.Equal(t, []string{"x.mp4"}, names(got))

	// Änderung der Tags wirkt sofort auf die Suche.
	require.NoError(t, d.SetTags(tagged.ID, nil))
	_, total, err = d.ListVideos(Query{Text: "sommerferien"})
	require.NoError(t, err)
	require.Equal(t, 0, total)
}

func TestSearchShortAndSpecial(t *testing.T) {
	d := openTest(t)
	addVideo(t, d, "Filme", "ab.mp4")
	addVideo(t, d, "Filme", "xyz.mp4")
	addVideo(t, d, "Filme", "100% echt.mp4")
	addVideo(t, d, "Filme", "a_b.mp4")
	addVideo(t, d, "Filme", `a"b.mp4`)

	got, _, err := d.ListVideos(Query{Text: "ab"})
	require.NoError(t, err)
	require.Equal(t, []string{"ab.mp4"}, names(got))

	got, _, err = d.ListVideos(Query{Text: "100%"})
	require.NoError(t, err)
	require.Equal(t, []string{"100% echt.mp4"}, names(got))

	got, _, err = d.ListVideos(Query{Text: `a"b`})
	require.NoError(t, err)
	require.Equal(t, []string{`a"b.mp4`}, names(got))

	// "_" ist kein Platzhalter: "a_" trifft nur a_b, nicht ab.
	got, _, err = d.ListVideos(Query{Text: "a_"})
	require.NoError(t, err)
	require.Equal(t, []string{"a_b.mp4"}, names(got))

	got, _, err = d.ListVideos(Query{Text: "%"})
	require.NoError(t, err)
	require.Equal(t, []string{"100% echt.mp4"}, names(got))
}

func TestFilters(t *testing.T) {
	d := openTest(t)
	a := addVideo(t, d, "R", "a.mp4")
	b := addVideo(t, d, "R", "b.mp4")
	c := addVideo(t, d, "R", "c.mp4")
	require.NoError(t, d.SetRating(a.ID, 5))
	require.NoError(t, d.SetRating(b.ID, 4))
	require.NoError(t, d.SetRating(c.ID, 2))
	require.NoError(t, d.SetFavorite(b.ID, true))
	require.NoError(t, d.SetFavorite(c.ID, true))
	require.NoError(t, d.SetTags(a.ID, []string{"x"}))
	require.NoError(t, d.SetTags(b.ID, []string{"x"}))
	require.NoError(t, d.SaveProgress(b.ID, 10, 100, time.Unix(1900000000, 0)))

	list := func(q Query) []string {
		got, total, err := d.ListVideos(q)
		require.NoError(t, err)
		require.Equal(t, len(got), total)
		return names(got)
	}
	require.Equal(t, []string{"a.mp4", "b.mp4"}, list(Query{MinRating: 4}))
	require.Equal(t, []string{"b.mp4", "c.mp4"}, list(Query{Favorite: true}))
	require.Equal(t, []string{"a.mp4", "b.mp4"}, list(Query{Tag: "X"}))
	require.Equal(t, []string{"b.mp4"}, list(Query{Recent: true}))
	require.Equal(t, []string{"b.mp4"}, list(Query{MinRating: 4, Favorite: true, Tag: "x", Recent: true}))
	require.Empty(t, list(Query{MinRating: 5, Favorite: true}))
}

func TestSortOrders(t *testing.T) {
	d := openTest(t)
	type spec struct {
		rel      string
		mtime    int64
		duration float64
		rating   int
		watched  int64
	}
	specs := []spec{
		{"b.mp4", 200, 20, 3, 0},
		{"a.mp4", 300, 10, 3, 5000},
		{"c.mp4", 100, 30, 1, 9000},
		{"D.mp4", 200, 20, 5, 7000},
	}
	for _, s := range specs {
		v := addVideo(t, d, "R", s.rel)
		var lw any
		if s.watched > 0 {
			lw = s.watched
		}
		_, err := d.sql.Exec("UPDATE videos SET mtime=?, duration=?, rating=?, last_watched=? WHERE id=?",
			s.mtime, s.duration, s.rating, lw, v.ID)
		require.NoError(t, err)
	}
	cases := []struct {
		sort      string
		asc, desc []string
	}{
		{"name", []string{"a.mp4", "b.mp4", "c.mp4", "D.mp4"}, []string{"D.mp4", "c.mp4", "b.mp4", "a.mp4"}},
		{"date", []string{"c.mp4", "b.mp4", "D.mp4", "a.mp4"}, []string{"a.mp4", "b.mp4", "D.mp4", "c.mp4"}},
		{"duration", []string{"a.mp4", "b.mp4", "D.mp4", "c.mp4"}, []string{"c.mp4", "b.mp4", "D.mp4", "a.mp4"}},
		{"rating", []string{"c.mp4", "a.mp4", "b.mp4", "D.mp4"}, []string{"D.mp4", "a.mp4", "b.mp4", "c.mp4"}},
		{"watched", []string{"b.mp4", "a.mp4", "D.mp4", "c.mp4"}, []string{"c.mp4", "D.mp4", "a.mp4", "b.mp4"}},
	}
	// Gleichstand wird immer nach Name aufsteigend aufgelöst; NULL (nie gesehen) zählt als kleinster Wert.
	for _, c := range cases {
		for _, desc := range []bool{false, true} {
			got, _, err := d.ListVideos(Query{Sort: c.sort, Desc: desc})
			require.NoError(t, err)
			want := c.asc
			if desc {
				want = c.desc
			}
			require.Equal(t, want, names(got), fmt.Sprintf("%s desc=%v", c.sort, desc))
		}
	}
}

func TestSetTagsNormalizes(t *testing.T) {
	d := openTest(t)
	v := addVideo(t, d, "R", "a.mp4")
	require.NoError(t, d.SetTags(v.ID, []string{"alt"}))
	require.NoError(t, d.SetTags(v.ID, []string{" Urlaub", "urlaub", "", "Strand"}))
	got, err := d.GetVideo(v.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"Strand", "Urlaub"}, got.Tags)

	tags, err := d.ListTags(false)
	require.NoError(t, err)
	require.Equal(t, []TagCount{{"Strand", 1}, {"Urlaub", 1}}, tags, "ungenutzter Tag 'alt' ist gelöscht")

	require.ErrorIs(t, d.SetTags(9999, []string{"x"}), ErrNotFound)
}

func TestSaveProgressWatched(t *testing.T) {
	d := openTest(t)
	v := addVideo(t, d, "R", "a.mp4")
	now := time.Unix(1900000000, 0)
	require.NoError(t, d.SaveProgress(v.ID, 50, 100, now))
	got, err := d.GetVideo(v.ID)
	require.NoError(t, err)
	require.False(t, got.Watched)
	require.Equal(t, 50.0, got.Position)
	require.NotNil(t, got.LastWatched)
	require.True(t, got.LastWatched.Equal(now))

	require.NoError(t, d.SaveProgress(v.ID, 91, 100, now))
	got, _ = d.GetVideo(v.ID)
	require.True(t, got.Watched)
	require.Equal(t, 0.0, got.Position)

	require.ErrorIs(t, d.SaveProgress(9999, 1, 2, now), ErrNotFound)
}

func TestRatingAndFavorite(t *testing.T) {
	d := openTest(t)
	v := addVideo(t, d, "R", "a.mp4")
	require.NoError(t, d.SetRating(v.ID, 3))
	require.NoError(t, d.SetFavorite(v.ID, true))
	got, _ := d.GetVideo(v.ID)
	require.Equal(t, 3, got.Rating)
	require.True(t, got.Favorite)
	require.Error(t, d.SetRating(v.ID, 6))
	require.Error(t, d.SetRating(v.ID, -1))
	require.ErrorIs(t, d.SetRating(9999, 1), ErrNotFound)
	require.ErrorIs(t, d.SetFavorite(9999, true), ErrNotFound)
	_, err := d.GetVideo(9999)
	require.ErrorIs(t, err, ErrNotFound)
}

func TestMissingHidden(t *testing.T) {
	d := openTest(t)
	a := addVideo(t, d, "R", "a.mp4")
	addVideo(t, d, "R", "b.mp4")
	_, err := d.MarkMissingExcept("R", map[int64]bool{a.ID: true})
	require.NoError(t, err)

	got, total, err := d.ListVideos(Query{})
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Equal(t, []string{"a.mp4"}, names(got))
	got, _, _ = d.ListVideos(Query{Text: "b.mp4"})
	require.Empty(t, got)

	fc, err := d.FolderCounts(false)
	require.NoError(t, err)
	require.Equal(t, []FolderCount{{"R", "", 1}}, fc)
}

func TestPaging(t *testing.T) {
	d := openTest(t)
	for i := 0; i < 5; i++ {
		addVideo(t, d, "R", fmt.Sprintf("v%d.mp4", i))
	}
	got, total, err := d.ListVideos(Query{Offset: 3, Limit: 10})
	require.NoError(t, err)
	require.Equal(t, 5, total)
	require.Equal(t, []string{"v3.mp4", "v4.mp4"}, names(got))
}

func TestSearchOperatorCharacters(t *testing.T) {
	d := openTest(t)
	addVideo(t, d, "R", "a*b und -x- AND (ab).mp4")
	for _, q := range []string{"a*b", "-x-", "AND", "(ab)", "NEAR", "OR", "^abc", "a:b"} {
		_, _, err := d.ListVideos(Query{Text: q})
		require.NoError(t, err, q)
	}
	got, _, err := d.ListVideos(Query{Text: "a*b -x- AND"})
	require.NoError(t, err)
	require.Len(t, got, 1)
}
