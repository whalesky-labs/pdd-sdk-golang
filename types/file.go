package types

import "io"

// File streams a file or a single chunk. The caller owns and closes Reader.
type File struct {
	Name   string
	Reader io.Reader
}
