package store

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func load(t *testing.T, dir string) (*Store, []string, error) {
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	var got []string
	err = s.Load(func(raw []byte) error {
		got = append(got, string(raw))
		return nil
	})
	return s, got, err
}

func TestReopenAndTornWrite(t *testing.T) {
	dir := t.TempDir()
	s, _, _ := load(t, dir)
	s.Append([]byte("un"))
	s.Append([]byte("deux"))

	// On simule une coupure au milieu d'une écriture.
	f, _ := os.OpenFile(filepath.Join(dir, "blocks"), os.O_APPEND|os.O_WRONLY, 0)
	f.Write([]byte{0, 0, 0, 9, 1, 2})
	f.Close()

	s, got, err := load(t, dir)
	if err != nil || !slices.Equal(got, []string{"un", "deux"}) {
		t.Fatalf("%v %v", got, err)
	}
	s.Append([]byte("trois"))
	_, got, err = load(t, dir)
	if err != nil || !slices.Equal(got, []string{"un", "deux", "trois"}) {
		t.Errorf("%v %v", got, err)
	}
}

func TestCorruptionInTheMiddle(t *testing.T) {
	dir := t.TempDir()
	s, _, _ := load(t, dir)
	s.Append([]byte("un"))
	s.Append([]byte("deux"))
	f, _ := os.OpenFile(filepath.Join(dir, "blocks"), os.O_WRONLY, 0)
	f.WriteAt([]byte("X"), 8) // abîme le premier bloc
	f.Close()

	if _, _, err := load(t, dir); !errors.Is(err, ErrCorrupt) {
		t.Errorf("obtenu %v", err)
	}
}
