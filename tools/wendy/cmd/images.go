package cmd

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

func uncompressedSize(path string) (int64, error) {
	switch {
	case strings.HasSuffix(path, ".wic.gz"), strings.HasSuffix(path, ".img.gz"):
		return gzUncompressedSize(path)
	case strings.HasSuffix(path, ".wic"), strings.HasSuffix(path, ".img"):
		info, err := os.Stat(path)
		if err != nil {
			return 0, err
		}
		return info.Size(), nil
	case strings.HasSuffix(path, ".wic.bmap"):
		return 0, errors.New(".wic.bmap is a block map; flash using the matching .wic.gz file")
	default:
		info, err := os.Stat(path)
		if err != nil {
			return 0, err
		}
		return info.Size(), nil
	}
}

func gzUncompressedSize(path string) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return 0, err
	}
	size := fi.Size()
	if size < 4 {
		return 0, fmt.Errorf("gzip file %s too small", path)
	}
	if _, err := f.Seek(-4, io.SeekEnd); err != nil {
		return 0, err
	}
	var buf [4]byte
	if _, err := io.ReadFull(f, buf[:]); err != nil {
		return 0, err
	}
	return int64(binary.LittleEndian.Uint32(buf[:])), nil
}
