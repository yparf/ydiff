package source

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// RawEntry is one record of `git diff --raw -z`.
type RawEntry struct {
	OldMode string
	NewMode string
	OldBlob string
	NewBlob string
	Status  byte
	Score   int
	OldPath string
	Path    string
}

// NumstatEntry is one record of `git diff --numstat -z`.
type NumstatEntry struct {
	Added   int
	Deleted int
	Binary  bool
	OldPath string
	Path    string
}

// Attrs holds the noise-related attributes of one path.
type Attrs struct {
	Generated bool
	Vendored  bool
	NoDiff    bool
}

// ParseRaw parses the output of `git diff --raw -z --no-abbrev`.
func ParseRaw(out []byte) ([]RawEntry, error) {
	fields := splitNUL(out)
	var entries []RawEntry
	for i := 0; i < len(fields); {
		meta := fields[i]
		i++
		if !strings.HasPrefix(meta, ":") {
			return nil, fmt.Errorf("raw: unexpected record %q", meta)
		}
		parts := strings.Fields(meta[1:])
		if len(parts) != 5 || parts[4] == "" {
			return nil, fmt.Errorf("raw: malformed record %q", meta)
		}
		e := RawEntry{
			OldMode: parts[0],
			NewMode: parts[1],
			OldBlob: parts[2],
			NewBlob: parts[3],
			Status:  parts[4][0],
		}
		if len(parts[4]) > 1 {
			score, err := strconv.Atoi(parts[4][1:])
			if err != nil {
				return nil, fmt.Errorf("raw: malformed score in %q", meta)
			}
			e.Score = score
		}
		paths := 1
		if e.Status == 'R' || e.Status == 'C' {
			paths = 2
		}
		if i+paths > len(fields) {
			return nil, fmt.Errorf("raw: missing path after %q", meta)
		}
		if paths == 2 {
			e.OldPath, e.Path = fields[i], fields[i+1]
		} else {
			e.OldPath, e.Path = fields[i], fields[i]
		}
		i += paths
		entries = append(entries, e)
	}
	return entries, nil
}

// ParseNumstat parses the output of `git diff --numstat -z`.
func ParseNumstat(out []byte) ([]NumstatEntry, error) {
	fields := splitNUL(out)
	var entries []NumstatEntry
	for i := 0; i < len(fields); {
		rec := fields[i]
		i++
		parts := strings.SplitN(rec, "\t", 3)
		if len(parts) != 3 {
			return nil, fmt.Errorf("numstat: malformed record %q", rec)
		}
		var e NumstatEntry
		if parts[0] == "-" && parts[1] == "-" {
			e.Binary = true
		} else {
			var err error
			if e.Added, err = strconv.Atoi(parts[0]); err != nil {
				return nil, fmt.Errorf("numstat: malformed count in %q", rec)
			}
			if e.Deleted, err = strconv.Atoi(parts[1]); err != nil {
				return nil, fmt.Errorf("numstat: malformed count in %q", rec)
			}
		}
		if parts[2] != "" {
			e.OldPath, e.Path = parts[2], parts[2]
		} else {
			// A rename: the path field is empty and two NUL-terminated paths follow.
			if i+2 > len(fields) {
				return nil, fmt.Errorf("numstat: missing rename paths after %q", rec)
			}
			e.OldPath, e.Path = fields[i], fields[i+1]
			i += 2
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// ParseCheckAttr parses the output of `git check-attr -z`, which is a flat
// list of <path> NUL <attr> NUL <value> NUL triples.
func ParseCheckAttr(out []byte) (map[string]Attrs, error) {
	fields := splitNUL(out)
	if len(fields)%3 != 0 {
		return nil, fmt.Errorf("check-attr: got %d fields, want a multiple of 3", len(fields))
	}
	attrs := make(map[string]Attrs)
	for i := 0; i < len(fields); i += 3 {
		path, name, value := fields[i], fields[i+1], fields[i+2]
		a := attrs[path]
		switch name {
		case "linguist-generated":
			a.Generated = isAttrTrue(value)
		case "linguist-vendored":
			a.Vendored = isAttrTrue(value)
		case "diff":
			a.NoDiff = value == "unset"
		}
		attrs[path] = a
	}
	return attrs, nil
}

func isAttrTrue(value string) bool {
	return value == "set" || value == "true"
}

func splitNUL(out []byte) []string {
	out = bytes.TrimSuffix(out, []byte{0})
	if len(out) == 0 {
		return nil
	}
	parts := bytes.Split(out, []byte{0})
	fields := make([]string, len(parts))
	for i, p := range parts {
		fields[i] = string(p)
	}
	return fields
}
