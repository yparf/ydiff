package source

import (
	"reflect"
	"testing"
)

func TestParseRaw(t *testing.T) {
	t.Run("parses modified and added entries", func(t *testing.T) {
		// Arrange
		out := []byte(":100644 100644 aaa bbb M\x00a.go\x00:000000 100755 000 ccc A\x00bin/run\x00")

		// Act
		got, err := ParseRaw(out)

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		want := []RawEntry{
			{OldMode: "100644", NewMode: "100644", OldBlob: "aaa", NewBlob: "bbb", Status: 'M', OldPath: "a.go", Path: "a.go"},
			{OldMode: "000000", NewMode: "100755", OldBlob: "000", NewBlob: "ccc", Status: 'A', OldPath: "bin/run", Path: "bin/run"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("reads both paths and the score of a rename", func(t *testing.T) {
		// Arrange
		out := []byte(":100644 100644 aaa bbb R086\x00old name.go\x00new\nname.go\x00")

		// Act
		got, err := ParseRaw(out)

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 {
			t.Fatalf("got %d entries, want 1", len(got))
		}
		e := got[0]
		if e.Status != 'R' || e.Score != 86 || e.OldPath != "old name.go" || e.Path != "new\nname.go" {
			t.Fatalf("got %+v", e)
		}
	})

	t.Run("returns nothing for empty output", func(t *testing.T) {
		// Arrange
		var out []byte

		// Act
		got, err := ParseRaw(out)

		// Assert
		if err != nil || len(got) != 0 {
			t.Fatalf("got %v, %v", got, err)
		}
	})

	t.Run("fails on a record without a path", func(t *testing.T) {
		// Arrange
		out := []byte(":100644 100644 aaa bbb M\x00")

		// Act
		_, err := ParseRaw(out)

		// Assert
		if err == nil {
			t.Fatal("expected an error")
		}
	})
}

func TestParseNumstat(t *testing.T) {
	t.Run("parses counts and paths with spaces", func(t *testing.T) {
		// Arrange
		out := []byte("3\t1\tdir/my file.go\x00")

		// Act
		got, err := ParseNumstat(out)

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		want := []NumstatEntry{{Added: 3, Deleted: 1, OldPath: "dir/my file.go", Path: "dir/my file.go"}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("marks dashes as binary", func(t *testing.T) {
		// Arrange
		out := []byte("-\t-\timg.png\x00")

		// Act
		got, err := ParseNumstat(out)

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || !got[0].Binary {
			t.Fatalf("got %+v, want one binary entry", got)
		}
	})

	t.Run("reads the two paths of a rename", func(t *testing.T) {
		// Arrange
		out := []byte("2\t2\t\x00login.go\x00auth.go\x001\t0\tz.go\x00")

		// Act
		got, err := ParseNumstat(out)

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		want := []NumstatEntry{
			{Added: 2, Deleted: 2, OldPath: "login.go", Path: "auth.go"},
			{Added: 1, Deleted: 0, OldPath: "z.go", Path: "z.go"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("handles newlines in paths", func(t *testing.T) {
		// Arrange
		out := []byte("1\t0\ta\nb.txt\x00")

		// Act
		got, err := ParseNumstat(out)

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].Path != "a\nb.txt" {
			t.Fatalf("got %+v", got)
		}
	})
}

func TestParseCheckAttr(t *testing.T) {
	t.Run("detects generated vendored and no diff attributes", func(t *testing.T) {
		// Arrange
		out := []byte("gen.go\x00linguist-generated\x00true\x00gen.go\x00linguist-vendored\x00unspecified\x00gen.go\x00diff\x00unspecified\x00" +
			"vendor/x.go\x00linguist-generated\x00unspecified\x00vendor/x.go\x00linguist-vendored\x00set\x00vendor/x.go\x00diff\x00unspecified\x00" +
			"blob.bin\x00linguist-generated\x00unspecified\x00blob.bin\x00linguist-vendored\x00unspecified\x00blob.bin\x00diff\x00unset\x00")

		// Act
		got, err := ParseCheckAttr(out)

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]Attrs{
			"gen.go":      {Generated: true},
			"vendor/x.go": {Vendored: true},
			"blob.bin":    {NoDiff: true},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("treats false as not generated", func(t *testing.T) {
		// Arrange
		out := []byte("a.go\x00linguist-generated\x00false\x00")

		// Act
		got, err := ParseCheckAttr(out)

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		if got["a.go"].Generated {
			t.Fatal("expected a.go not to be generated")
		}
	})

	t.Run("fails on a truncated triple", func(t *testing.T) {
		// Arrange
		out := []byte("a.go\x00diff\x00")

		// Act
		_, err := ParseCheckAttr(out)

		// Assert
		if err == nil {
			t.Fatal("expected an error")
		}
	})
}
