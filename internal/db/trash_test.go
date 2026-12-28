package db

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTrashedIsDerivedFromPath(t *testing.T) {
	d := openTest(t)
	cases := []struct {
		rel, dir string
		trashed  bool
	}{
		{"Urlaub/.Trash/x.mp4", "Urlaub", true},
		{".Trash/x.mp4", "", true},
		{"Urlaub/x.mp4", "Urlaub", false},
		{"x.mp4", "", false},
		{"Kein.Trash/x.mp4", "Kein.Trash", false},
	}
	for _, c := range cases {
		v := addVideo(t, d, "Filme", c.rel)
		got, err := d.GetVideo(v.ID)
		require.NoError(t, err)
		assert.Equal(t, c.trashed, got.Trashed, c.rel)
		assert.Equal(t, c.dir, got.Dir, c.rel)
		assert.Equal(t, "x.mp4", got.Name, c.rel)
	}
}

func TestListsSeparateTrash(t *testing.T) {
	d := openTest(t)
	keep := addVideo(t, d, "Filme", "Urlaub/a.mp4")
	gone := addVideo(t, d, "Filme", "Urlaub/.Trash/b.mp4")
	require.NoError(t, d.SetTags(keep.ID, []string{"Meer"}))
	require.NoError(t, d.SetTags(gone.ID, []string{"Meer", "Weg"}))

	for _, q := range []Query{{}, {Root: "Filme", Dir: "Urlaub"}, {Tag: "Meer"}, {Text: "mp4"}} {
		got, total, err := d.ListVideos(q)
		require.NoError(t, err)
		assert.Equal(t, 1, total)
		assert.Equal(t, []string{"Urlaub/a.mp4"}, names(got))
		q.Trashed = true
		got, total, err = d.ListVideos(q)
		require.NoError(t, err)
		assert.Equal(t, 1, total)
		assert.Equal(t, []string{"Urlaub/.Trash/b.mp4"}, names(got))
	}

	for _, trashed := range []bool{false, true} {
		fc, err := d.FolderCounts(trashed)
		require.NoError(t, err)
		assert.Equal(t, []FolderCount{{Root: "Filme", Dir: "Urlaub", Count: 1}}, fc)
	}
	tags, err := d.ListTags(false)
	require.NoError(t, err)
	assert.Equal(t, []TagCount{{"Meer", 1}}, tags)
	tags, err = d.ListTags(true)
	require.NoError(t, err)
	assert.Equal(t, []TagCount{{"Meer", 1}, {"Weg", 1}}, tags)
}

func TestTrashAndRestoreKeepUserData(t *testing.T) {
	d := openTest(t)
	v := addVideo(t, d, "Filme", "a.mp4")
	require.NoError(t, d.SetRating(v.ID, 4))
	require.NoError(t, d.SetTags(v.ID, []string{"Meer"}))
	require.NoError(t, d.TrashVideo(v.ID, ".Trash/a (2).mp4", "a.mp4"))
	got, err := d.GetVideo(v.ID)
	require.NoError(t, err)
	assert.True(t, got.Trashed)
	assert.Equal(t, "a.mp4", got.OrigName)
	assert.Equal(t, "a (2).mp4", got.Name)

	require.NoError(t, d.MoveVideo(v.ID, "Filme", "a.mp4"))
	got, err = d.GetVideo(v.ID)
	require.NoError(t, err)
	assert.False(t, got.Trashed)
	assert.Empty(t, got.OrigName)
	assert.Equal(t, 4, got.Rating)
	assert.Equal(t, []string{"Meer"}, got.Tags)
	assert.ErrorIs(t, d.TrashVideo(999, ".Trash/x.mp4", "x.mp4"), ErrNotFound)
}

func TestDeleteVideo(t *testing.T) {
	d := openTest(t)
	v := addVideo(t, d, "Filme", ".Trash/strand.mp4")
	other := addVideo(t, d, "Filme", "b.mp4")
	require.NoError(t, d.SetTags(v.ID, []string{"Weg", "Meer"}))
	require.NoError(t, d.SetTags(other.ID, []string{"Meer"}))
	require.NoError(t, d.DeleteVideo(v.ID))
	_, err := d.GetVideo(v.ID)
	assert.ErrorIs(t, err, ErrNotFound)
	assert.ErrorIs(t, d.DeleteVideo(v.ID), ErrNotFound)
	var n int
	require.NoError(t, d.sql.QueryRow("SELECT COUNT(*) FROM video_fts WHERE rowid = ?", v.ID).Scan(&n))
	assert.Zero(t, n)
	require.NoError(t, d.sql.QueryRow("SELECT COUNT(*) FROM tags").Scan(&n))
	assert.Equal(t, 1, n)
}

func TestListSizesIgnoresPaging(t *testing.T) {
	d := openTest(t)
	a := addVideo(t, d, "Filme", "a.mp4")
	b := addVideo(t, d, "Filme", "b.mp4")
	addVideo(t, d, "Filme", ".Trash/c.mp4")
	got, err := d.ListSizes(Query{Limit: 1, Offset: 1})
	require.NoError(t, err)
	assert.ElementsMatch(t, []VideoSize{{a.ID, 1234}, {b.ID, 1234}}, got)
}

func TestFinishPreviewAfterTrashIsStale(t *testing.T) {
	d := openTest(t)
	v := addVideo(t, d, "Filme", "a.mp4")
	claimed, err := d.GetVideo(v.ID)
	require.NoError(t, err)
	require.NoError(t, d.TrashVideo(v.ID, ".Trash/a.mp4", "a.mp4"))
	ok, err := d.FinishPreview(claimed, "failed", "Datei weg")
	require.NoError(t, err)
	assert.False(t, ok)
	got, err := d.GetVideo(v.ID)
	require.NoError(t, err)
	assert.Equal(t, "pending", got.PreviewState)
}
