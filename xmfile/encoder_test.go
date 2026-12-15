package xmfile

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func collectTestModules(t *testing.T) []string {
	t.Helper()

	var filenames []string
	err := filepath.WalkDir("testdata/modules", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".xm") {
			return nil
		}
		filenames = append(filenames, path)
		return nil
	})
	if err != nil {
		t.Fatalf("scan testdata: %v", err)
	}

	sort.Strings(filenames)

	return filenames
}

func TestEncodeDecode(t *testing.T) {
	filenames := collectTestModules(t)
	if len(filenames) == 0 {
		t.Skip("no XM fixtures found in testdata")
	}

	for _, filename := range filenames {
		t.Run(strings.TrimSuffix(filename, ".xm"), func(t *testing.T) {
			data, err := os.ReadFile(filename)
			if err != nil {
				t.Fatal(err)
			}

			parser := NewParser(ParserConfig{NeedStrings: true})
			m, err := parser.ParseFromBytes(data)
			if err != nil {
				t.Fatalf("parse original: %v", err)
			}

			encoded, err := Encode(m)
			if err != nil {
				t.Fatalf("encode: %v", err)
			}

			reparsed, err := NewParser(ParserConfig{NeedStrings: true}).ParseFromBytes(encoded)
			if err != nil {
				t.Fatalf("parse encoded XM: %v", err)
			}

			want := *m
			want.EmptyPattern = reparsed.EmptyPattern
			if !reflect.DeepEqual(&want, reparsed) {
				t.Fatal("module changed after encode/parse round trip")
			}
		})
	}
}
