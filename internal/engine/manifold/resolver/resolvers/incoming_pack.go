package resolvers

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-git/v5/plumbing/format/packfile"
)

type incomingPack struct {
	billy.File
	clone *cloneStorage
}

func (p *incomingPack) Close() error {
	size, endErr := p.Seek(0, io.SeekEnd)
	_, startErr := p.Seek(0, io.SeekStart)
	if err := errors.Join(endErr, startErr, p.refuseLarge()); err != nil {
		return err
	}
	_, startErr = p.Seek(0, io.SeekStart)
	pack, err := p.clone.Storage.PackfileWriter()
	if err != nil {
		return err
	}
	p.clone.folder.left.Add(size)
	_, err = io.Copy(pack, p.File)
	return errors.Join(startErr, err, pack.Close(), p.File.Close(), p.clone.folder.Remove(p.Name()))
}

func (p *incomingPack) refuseLarge() error {
	scanner := packfile.NewScanner(p.File)
	_, objects, err := scanner.Header()
	for range objects {
		size, err := p.unpackedSize(scanner)
		if err != nil {
			return err
		}
		if size > p.clone.limit {
			return fmt.Errorf("%w: one file of %d bytes", ErrRepositoryTooLarge, size)
		}
	}
	return err
}

func (p *incomingPack) unpackedSize(
	scanner *packfile.Scanner,
) (uint64, error) {
	header, err := scanner.NextObjectHeader()
	if err != nil {
		return 0, err
	}
	size := uint64(max(header.Length, 0))
	if size > p.clone.limit || !header.Type.IsDelta() {
		return size, nil
	}
	var delta bytes.Buffer
	_, _, err = scanner.NextObject(&delta)
	_, baseErr := binary.ReadUvarint(&delta)
	result, resultErr := binary.ReadUvarint(&delta)
	return result, errors.Join(err, baseErr, resultErr)
}
