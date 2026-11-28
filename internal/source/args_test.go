package source

import "testing"

func TestParseArgs(t *testing.T) {
	t.Run("labels a worktree relative to cwd", func(t *testing.T) {
		// Arrange
		args := []string{"/work/api/main:abc:def"}

		// Act
		got, err := ParseArgs(args, "/work")

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		want := Spec{Dir: "/work/api/main", Label: "api/main", Before: "abc", After: "def"}
		if got[0] != want {
			t.Fatalf("got %+v, want %+v", got[0], want)
		}
	})

	t.Run("uses the empty tree when before is empty", func(t *testing.T) {
		// Arrange
		args := []string{"/work/web/feat-x::def"}

		// Act
		got, err := ParseArgs(args, "/work")

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		if got[0].Before != EmptyTree || !got[0].IsNew {
			t.Fatalf("got %+v, want empty tree and IsNew", got[0])
		}
	})

	t.Run("keeps the absolute path for a dir outside cwd", func(t *testing.T) {
		// Arrange
		args := []string{"/other/repo/wt:abc:def"}

		// Act
		got, err := ParseArgs(args, "/work")

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		if got[0].Label != "/other/repo/wt" {
			t.Fatalf("got label %q", got[0].Label)
		}
	})

	t.Run("does not treat a sibling with a shared prefix as inside cwd", func(t *testing.T) {
		// Arrange
		args := []string{"/workshop/wt:abc:def"}

		// Act
		got, err := ParseArgs(args, "/work")

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		if got[0].Label != "/workshop/wt" {
			t.Fatalf("got label %q", got[0].Label)
		}
	})

	t.Run("keeps colons inside the dir", func(t *testing.T) {
		// Arrange
		args := []string{"/work/a:b:abc:def"}

		// Act
		got, err := ParseArgs(args, "/work")

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		if got[0].Dir != "/work/a:b" || got[0].Before != "abc" || got[0].After != "def" {
			t.Fatalf("got %+v", got[0])
		}
	})

	t.Run("rejects malformed arguments", func(t *testing.T) {
		cases := map[string][]string{
			"no args":       nil,
			"one field":     {"/work/a"},
			"two fields":    {"/work/a:abc"},
			"relative dir":  {"work/a:abc:def"},
			"missing after": {"/work/a:abc:"},
		}
		for name, args := range cases {
			// Arrange
			cwd := "/work"

			// Act
			_, err := ParseArgs(args, cwd)

			// Assert
			if err == nil {
				t.Errorf("%s: expected an error", name)
			}
		}
	})
}
