package services

import (
	"testing"

	"github.com/ivancarlosti/webgam/internal/gam"
)

func TestParseDirectoryCSV(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		limit     int
		want      []DirectoryEntry
		truncated bool
	}{
		{
			name:  "header and quoted comma",
			input: "primaryEmail,fullname\njane@example.com,\"Doe, Jane\"\njohn@example.com,John Doe\n",
			want: []DirectoryEntry{
				{Email: "jane@example.com", Name: "Doe, Jane"},
				{Email: "john@example.com", Name: "John Doe"},
			},
		},
		{
			name:  "headerless reversed columns",
			input: "Jane Doe,jane@example.com\n",
			want:  []DirectoryEntry{{Email: "jane@example.com", Name: "Jane Doe"}},
		},
		{
			name:  "header only",
			input: "email,name\n",
			want:  []DirectoryEntry{},
		},
		{
			name:  "duplicate addresses",
			input: "email,name\njane@example.com,Jane\nJANE@example.com,Jane\n",
			want:  []DirectoryEntry{{Email: "jane@example.com", Name: "Jane"}},
		},
		{
			name:  "preamble line",
			input: "Getting all users...\nemail,name\njane@example.com,Jane\n",
			want:  []DirectoryEntry{{Email: "jane@example.com", Name: "Jane"}},
		},
		{
			name:  "single column",
			input: "primaryEmail\njane@example.com\n",
			want:  []DirectoryEntry{{Email: "jane@example.com"}},
		},
		{
			name:  "row without an address",
			input: "email,name\nnot-an-address,Jane\njane@example.com,Jane\n",
			want:  []DirectoryEntry{{Email: "jane@example.com", Name: "Jane"}},
		},
		{
			name:  "alias is not a name",
			input: "email,alias\njane@example.com,jane.doe@example.com\n",
			want:  []DirectoryEntry{{Email: "jane@example.com"}},
		},
		{
			name:      "limit",
			input:     "email,name\njane@example.com,Jane\njohn@example.com,John\njim@example.com,Jim\n",
			limit:     2,
			want:      []DirectoryEntry{{Email: "jane@example.com", Name: "Jane"}, {Email: "john@example.com", Name: "John"}},
			truncated: true,
		},
		{
			name:  "empty",
			input: "",
			want:  []DirectoryEntry{},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, truncated := parseDirectoryCSV([]byte(testCase.input), testCase.limit)
			if truncated != testCase.truncated {
				t.Errorf("truncated = %v, want %v", truncated, testCase.truncated)
			}
			if len(got) != len(testCase.want) {
				t.Fatalf("got %d entries, want %d: %v", len(got), len(testCase.want), got)
			}
			for index := range got {
				if got[index] != testCase.want[index] {
					t.Errorf("entry %d = %+v, want %+v", index, got[index], testCase.want[index])
				}
			}
		})
	}
}

// TestDirectoryCommandsPassTheStrictGuard keeps the pickers available while
// GAM_ALLOW_RAW_COMMANDS is false, like every other inspection recipe.
func TestDirectoryCommandsPassTheStrictGuard(t *testing.T) {
	for _, command := range directoryCommands {
		if err := gam.Validate(command.argv, false); err != nil {
			t.Errorf("%s: %v", command.kind, err)
		}
		if gam.RequiresRaw(command.argv) {
			t.Errorf("%s: the listing must not need GAM_ALLOW_RAW_COMMANDS", command.kind)
		}
	}
}

// TestDirectoryCacheIsPerProject covers the cache the pickers rely on: a stored
// listing is served as cached, and one project never sees another's directory.
func TestDirectoryCacheIsPerProject(t *testing.T) {
	service := &GAMService{}
	if _, ok := service.cachedDirectory("acme"); ok {
		t.Fatal("an empty cache must miss")
	}
	service.storeDirectory("acme", Directory{
		Users:  []DirectoryEntry{{Email: "jane@example.com", Name: "Jane"}},
		Groups: []DirectoryEntry{},
	})
	cached, ok := service.cachedDirectory("acme")
	if !ok {
		t.Fatal("the stored listing was not found")
	}
	if !cached.Cached {
		t.Error("a hit must be marked cached")
	}
	if len(cached.Users) != 1 || cached.Users[0].Email != "jane@example.com" {
		t.Errorf("cached users = %+v", cached.Users)
	}
	if _, ok := service.cachedDirectory("other"); ok {
		t.Error("a listing must not leak to another project")
	}
}
