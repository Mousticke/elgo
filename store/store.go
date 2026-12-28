// Package store enregistre la chaîne sur disque.
//
// Le fichier "blocks" ne fait que grandir. Chaque enregistrement est :
// 4 octets de longueur, 4 octets de somme de contrôle, puis le bloc en RLP.
package store

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

const maxRecord = 16 << 20

var ErrCorrupt = errors.New("store: fichier de blocs corrompu")

type Store struct {
	dir    string
	blocks *os.File
}

// Open ouvre (ou crée) le dossier de données.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "blocks"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	return &Store{dir, f}, nil
}

func (s *Store) Close() error { return s.blocks.Close() }

// Load appelle fn pour chaque bloc, dans l'ordre d'écriture.
// Un dernier enregistrement incomplet (coupure de courant) est effacé.
// À appeler avant le premier Append.
func (s *Store) Load(fn func(raw []byte) error) error {
	info, err := s.blocks.Stat()
	if err != nil {
		return err
	}
	size := info.Size()
	var offset int64
	for offset < size {
		var header [8]byte
		if size-offset < 8 {
			break // en-tête incomplet
		}
		if _, err := s.blocks.ReadAt(header[:], offset); err != nil {
			return err
		}
		n := int64(binary.BigEndian.Uint32(header[:4]))
		if n == 0 || n > maxRecord {
			return ErrCorrupt
		}
		end := offset + 8 + n
		if end > size {
			break // contenu incomplet
		}
		raw := make([]byte, n)
		if _, err := s.blocks.ReadAt(raw, offset+8); err != nil {
			return err
		}
		if crc32.ChecksumIEEE(raw) != binary.BigEndian.Uint32(header[4:]) {
			if end == size {
				break // dernière écriture interrompue
			}
			return ErrCorrupt // abîmé au milieu : ne rien effacer
		}
		if err := fn(raw); err != nil {
			return err
		}
		offset = end
	}
	if err := s.blocks.Truncate(offset); err != nil {
		return err
	}
	_, err = s.blocks.Seek(offset, io.SeekStart)
	return err
}

// Append ajoute un bloc et attend qu'il soit réellement écrit (fsync).
func (s *Store) Append(raw []byte) error {
	record := make([]byte, 8, 8+len(raw))
	binary.BigEndian.PutUint32(record[:4], uint32(len(raw)))
	binary.BigEndian.PutUint32(record[4:], crc32.ChecksumIEEE(raw))
	if _, err := s.blocks.Write(append(record, raw...)); err != nil {
		return err
	}
	return s.blocks.Sync()
}

// Put remplace un petit fichier de façon atomique : on écrit à côté puis
// on renomme, pour ne jamais laisser un fichier à moitié écrit.
func (s *Store) Put(name string, value []byte) error {
	tmp := filepath.Join(s.dir, name+".tmp")
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(value)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, name))
}

// Get lit un petit fichier ; nil s'il n'existe pas encore.
func (s *Store) Get(name string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(s.dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return b, err
}
