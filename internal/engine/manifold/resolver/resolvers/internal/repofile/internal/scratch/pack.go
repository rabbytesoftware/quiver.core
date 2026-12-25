package scratch

import (
	"errors"
	"fmt"
	"io"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/format/idxfile"
	"github.com/go-git/go-git/v5/plumbing/format/packfile"
)

const (
	packName = "objects/pack/pack-%s.%s"
	incoming = "incoming.pack"
)

func (s *scratch) Take(
	pack io.Reader,
) error {
	checksum, err := s.index(pack)
	if err != nil {
		return err
	}
	if err := s.disk.Rename(incoming, fmt.Sprintf(packName, checksum, "pack")); err != nil {
		return err
	}
	s.Reindex()
	return nil
}

func (s *scratch) index(
	pack io.Reader,
) (checksum plumbing.Hash, err error) {
	file, err := s.disk.Create(incoming)
	if err != nil {
		return plumbing.ZeroHash, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if _, err := io.Copy(file, pack); err != nil {
		return plumbing.ZeroHash, err
	}
	if err := refuseLargeObjects(file, s.limit); err != nil {
		return plumbing.ZeroHash, err
	}
	return s.writeIndex(file)
}

func refuseLargeObjects(
	pack billy.File,
	limit int64,
) error {
	scanner, err := fromTheStart(pack)
	if err != nil {
		return err
	}
	_, objects, err := scanner.Header()
	if err != nil {
		return err
	}
	for range objects {
		size, err := nextSize(scanner)
		if err != nil {
			return err
		}
		if size > uint64(max(limit, 0)) {
			return fmt.Errorf("%w: one file of %d bytes", ErrFull, size)
		}
	}
	return nil
}

func nextSize(
	scanner *packfile.Scanner,
) (uint64, error) {
	header, err := scanner.NextObjectHeader()
	if err != nil {
		return 0, err
	}
	if !header.Type.IsDelta() {
		return uint64(max(header.Length, 0)), nil
	}
	instructions := &head{}
	if _, _, err := scanner.NextObject(instructions); err != nil {
		return 0, err
	}
	return instructions.secondNumber()
}

func (s *scratch) writeIndex(
	pack billy.File,
) (checksum plumbing.Hash, err error) {
	scanner, err := fromTheStart(pack)
	if err != nil {
		return plumbing.ZeroHash, err
	}
	entries := new(idxfile.Writer)
	parser, err := packfile.NewParser(scanner, entries)
	if err != nil {
		return plumbing.ZeroHash, err
	}
	checksum, err = parser.Parse()
	if err != nil {
		return plumbing.ZeroHash, err
	}
	index, err := entries.Index()
	if err != nil {
		return plumbing.ZeroHash, err
	}
	file, err := s.disk.Create(fmt.Sprintf(packName, checksum, "idx"))
	if err != nil {
		return plumbing.ZeroHash, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	_, err = idxfile.NewEncoder(file).Encode(index)
	return checksum, err
}

func fromTheStart(
	pack billy.File,
) (*packfile.Scanner, error) {
	if _, err := pack.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	return packfile.NewScanner(pack), nil
}
