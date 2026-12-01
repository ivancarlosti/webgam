package services

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ivancarlosti/webgam/internal/gam"
)

const (
	// directoryTTL is how long one project's listing is reused. The directory
	// changes slowly; a refresh button on the page sends ?refresh=1.
	directoryTTL = 5 * time.Minute
	// directoryTimeout bounds the two print commands together. It is the
	// smaller of the configured timeout and this ceiling, because the endpoint
	// answers synchronously.
	directoryTimeout = 2 * time.Minute
	// directoryBufferBytes caps the stdout of one print command. A 100 000
	// user domain prints a few megabytes of CSV; the cap keeps one runaway
	// listing from filling memory.
	directoryBufferBytes = 8 << 20
	// directoryErrorBytes caps the stderr read for the error message.
	directoryErrorBytes = 64 << 10
	// directoryMaxEntries caps how many rows are kept per list.
	directoryMaxEntries = 20000
	// directoryUsers and directoryGroups name the two lists.
	directoryUsers  = "users"
	directoryGroups = "groups"
)

// directoryCommands are the two read-only listings behind the pickers. The
// field names follow the GAM CSV output; the parser does not depend on the
// order, only on the address being present.
var directoryCommands = []struct {
	kind string
	argv []string
}{
	{directoryUsers, []string{"print", "users", "fields", "primaryEmail,fullname"}},
	{directoryGroups, []string{"print", "groups", "fields", "email,name"}},
}

// DirectoryEntry is one person or group the pickers can suggest.
type DirectoryEntry struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}

// Directory is the listing of one project. Error is set when one of the two
// commands failed: the other list is still returned, because a partial
// directory is more useful than none.
type Directory struct {
	Users     []DirectoryEntry `json:"users"`
	Groups    []DirectoryEntry `json:"groups"`
	FetchedAt time.Time        `json:"fetched_at"`
	Cached    bool             `json:"cached"`
	Truncated bool             `json:"truncated"`
	Error     string           `json:"error,omitempty"`
}

// directoryCacheEntry is one cached listing.
type directoryCacheEntry struct {
	directory Directory
	at        time.Time
}

// ListDirectory returns the users and groups of one project, from the cache
// unless refresh is set. It never mutates Google Workspace data: both commands
// are `print` and pass the strict half of the command guard.
func (s *GAMService) ListDirectory(ctx context.Context, slug string, refresh bool) (Directory, error) {
	if !refresh {
		if cached, ok := s.cachedDirectory(slug); ok {
			return cached, nil
		}
	}
	credentials, err := s.projects.Credentials(ctx, slug)
	if err != nil {
		return Directory{}, err
	}
	bin, err := s.paths.ResolveBin()
	if err != nil {
		return Directory{}, Unavailable(CodeGamMissing, "%v", err)
	}
	timeout := s.settings.Timeout()
	if timeout <= 0 || timeout > directoryTimeout {
		timeout = directoryTimeout
	}
	env := s.paths.GamEnv(gam.EnvOptions{
		Section:     credentials.Section,
		OAuthFile:   credentials.OAuthToken,
		ServiceFile: credentials.ServiceAccount,
	})

	directory := Directory{
		Users:     []DirectoryEntry{},
		Groups:    []DirectoryEntry{},
		FetchedAt: time.Now().UTC(),
	}
	var problems []string
	for _, command := range directoryCommands {
		entries, truncated, listErr := printDirectory(ctx, bin, credentials.Project.ConfigDir,
			env, command.argv, timeout)
		if truncated {
			directory.Truncated = true
		}
		if listErr != nil {
			problems = append(problems, command.kind+": "+listErr.Error())
			continue
		}
		if command.kind == directoryUsers {
			directory.Users = entries
			continue
		}
		directory.Groups = entries
	}
	directory.Error = strings.Join(problems, "; ")
	if err := ctx.Err(); err != nil {
		return Directory{}, err
	}
	s.storeDirectory(slug, directory)
	return directory, nil
}

// cachedDirectory returns a fresh listing, marked as cached.
func (s *GAMService) cachedDirectory(slug string) (Directory, bool) {
	s.dirMu.Lock()
	defer s.dirMu.Unlock()
	entry, ok := s.dirCache[slug]
	if !ok || time.Since(entry.at) >= directoryTTL {
		return Directory{}, false
	}
	directory := entry.directory
	directory.Cached = true
	return directory, true
}

// storeDirectory remembers a listing for the next request.
func (s *GAMService) storeDirectory(slug string, directory Directory) {
	s.dirMu.Lock()
	defer s.dirMu.Unlock()
	if s.dirCache == nil {
		s.dirCache = map[string]directoryCacheEntry{}
	}
	s.dirCache[slug] = directoryCacheEntry{directory: directory, at: time.Now()}
}

// printDirectory runs one listing under the strict guard, so the directory can
// never become a back door for a command that needs GAM_ALLOW_RAW_COMMANDS.
func printDirectory(ctx context.Context, bin, dir string, env, argv []string,
	timeout time.Duration) ([]DirectoryEntry, bool, error) {
	if err := gam.Validate(argv, false); err != nil {
		return nil, false, err
	}
	stdout := gam.NewBuffer(directoryBufferBytes)
	stderr := gam.NewBuffer(directoryErrorBytes)
	code, runErr := gam.Run(ctx, gam.ExecOptions{Bin: bin, Argv: argv, Dir: dir, Env: env},
		stdout, stderr, timeout)
	if runErr != nil {
		return nil, stdout.Truncated(), runErr
	}
	if code != 0 {
		message := firstLine(stderr.String())
		if message == "" {
			message = "gam exited with code " + strconv.Itoa(code)
		}
		return nil, stdout.Truncated(), errors.New(message)
	}
	entries, truncated := parseDirectoryCSV([]byte(stdout.String()), directoryMaxEntries)
	return entries, truncated || stdout.Truncated(), nil
}

// parseDirectoryCSV reads the CSV `gam print users|groups fields ...` writes.
// The address is found by value, never by column position, so a different
// header order, a single column listing or a leading progress line still
// parses. Rows without an address (the header itself, a note) are skipped.
func parseDirectoryCSV(data []byte, limit int) ([]DirectoryEntry, bool) {
	data = trimDirectoryPreamble(data)
	if len(data) == 0 {
		return []DirectoryEntry{}, false
	}
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	reader.TrimLeadingSpace = true
	seen := make(map[string]bool)
	entries := make([]DirectoryEntry, 0, 64)
	for {
		record, err := reader.Read()
		if err != nil {
			// io.EOF ends the listing; any other error means the rest of a
			// truncated buffer, and the rows read so far are still good.
			break
		}
		email, name := directoryRow(record)
		if email == "" {
			continue
		}
		key := strings.ToLower(email)
		if seen[key] {
			continue
		}
		seen[key] = true
		entries = append(entries, DirectoryEntry{Email: email, Name: name})
		if limit > 0 && len(entries) >= limit {
			sortDirectory(entries)
			return entries, true
		}
	}
	sortDirectory(entries)
	return entries, false
}

// trimDirectoryPreamble drops the blank and informational lines before the
// CSV, so one log line cannot discard an otherwise valid listing.
func trimDirectoryPreamble(data []byte) []byte {
	lines := bytes.Split(data, []byte("\n"))
	for index, line := range lines {
		trimmed := bytes.TrimSpace(bytes.TrimPrefix(line, []byte("\xef\xbb\xbf")))
		if len(trimmed) == 0 {
			continue
		}
		if bytes.IndexByte(trimmed, '@') >= 0 || directoryHeader(trimmed) {
			return bytes.Join(lines[index:], []byte("\n"))
		}
	}
	return nil
}

// directoryHeader reports whether the line is the CSV header of a listing.
func directoryHeader(line []byte) bool {
	first := strings.ToLower(strings.Trim(string(line), "\" \t\r"))
	if index := strings.IndexByte(first, ','); index >= 0 {
		first = first[:index]
	}
	switch strings.Trim(first, "\" ") {
	case "primaryemail", "email", "mail", "name", "fullname", "id":
		return true
	default:
		return false
	}
}

// directoryRow returns the address and the display name of one record. The
// other column is the name unless it is another address, which happens when a
// listing carries an alias.
func directoryRow(record []string) (string, string) {
	for index, cell := range record {
		email := strings.TrimSpace(cell)
		if !emailPattern.MatchString(email) {
			continue
		}
		for other, candidate := range record {
			if other == index {
				continue
			}
			candidate = strings.TrimSpace(candidate)
			if candidate != "" && !emailPattern.MatchString(candidate) {
				return email, candidate
			}
		}
		return email, ""
	}
	return "", ""
}

// sortDirectory keeps the suggestion list predictable: case-insensitive by
// address, the order the browser shows it in.
func sortDirectory(entries []DirectoryEntry) {
	sort.Slice(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].Email) < strings.ToLower(entries[j].Email)
	})
}
