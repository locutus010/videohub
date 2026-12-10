package media

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeBytes(t *testing.T, path string, data []byte) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, data, 0o644))
}

func TestFingerprintStable(t *testing.T) {
	dir := t.TempDir()
	data := make([]byte, 300*1024)
	for i := range data {
		data[i] = byte(i * 7)
	}
	a, b := filepath.Join(dir, "a.bin"), filepath.Join(dir, "b.bin")
	writeBytes(t, a, data)
	writeBytes(t, b, data)

	fa, err := Fingerprint(a)
	require.NoError(t, err)
	fb, err := Fingerprint(b)
	require.NoError(t, err)
	assert.Equal(t, fa, fb)
	assert.Regexp(t, `^\d+-[0-9a-f]{32}$`, fa)

	data[len(data)-1] ^= 0xff
	writeBytes(t, b, data)
	fc, err := Fingerprint(b)
	require.NoError(t, err)
	assert.NotEqual(t, fa, fc)
}

func TestFingerprintSmallAndEmptyAndMissing(t *testing.T) {
	dir := t.TempDir()
	small := filepath.Join(dir, "small")
	writeBytes(t, small, []byte("hallo"))
	f, err := Fingerprint(small)
	require.NoError(t, err)
	assert.Regexp(t, `^5-[0-9a-f]{32}$`, f)

	empty := filepath.Join(dir, "empty")
	writeBytes(t, empty, nil)
	f, err = Fingerprint(empty)
	require.NoError(t, err)
	assert.Regexp(t, `^0-[0-9a-f]{32}$`, f)

	_, err = Fingerprint(filepath.Join(dir, "fehlt"))
	assert.Error(t, err)
}

func TestFingerprintMiddleIgnored(t *testing.T) {
	dir := t.TempDir()
	data := make([]byte, 400*1024)
	p := filepath.Join(dir, "x")
	writeBytes(t, p, data)
	f1, _ := Fingerprint(p)
	data[200*1024] = 1
	writeBytes(t, p, data)
	f2, _ := Fingerprint(p)
	assert.Equal(t, f1, f2, "nur Anfang, Ende und Größe zählen")
}

func TestFingerprintBoundary128KiB(t *testing.T) {
	dir := t.TempDir()
	data := make([]byte, 128*1024)
	p := filepath.Join(dir, "x")
	writeBytes(t, p, data)
	f1, _ := Fingerprint(p)
	data[64*1024] = 1 // genau an der Grenze: ganzer Inhalt zählt
	writeBytes(t, p, data)
	f2, _ := Fingerprint(p)
	assert.NotEqual(t, f1, f2)
}
