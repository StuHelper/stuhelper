package bhpan

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
)

var objectIdentityPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

// Identity holds only the stable provider account identifier.
type Identity struct {
	ID string `json:"id"`
}

type Library struct {
	Type     string `json:"type,omitempty"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Revision string `json:"rev"`
}

type Quota struct {
	Allocated int64 `json:"allocated"`
	Used      int64 `json:"used"`
}

func (q Quota) Available() int64 {
	if q.Used >= q.Allocated {
		return 0
	}
	return q.Allocated - q.Used
}

type Entry struct {
	Revision     string `json:"rev,omitempty"`
	OriginalPath string `json:"path,omitempty"`
	ID           string `json:"docid"`
	Name         string `json:"name"`
	Size         int64  `json:"size"`
	Created      int64  `json:"create_time"`
	Modified     int64  `json:"modified"`
}

type Directory struct {
	Directories []Entry `json:"dirs"`
	Files       []Entry `json:"files"`
}

type FileMetadata struct {
	ObjectID   string
	DocumentID string
	Name       string
	Revision   string
	Size       int64
	LibraryID  string
}

func (d *Directory) UnmarshalJSON(data []byte) error {
	type wire Directory
	var out wire
	if json.Unmarshal(data, &out) != nil || out.Directories == nil || out.Files == nil {
		return ErrProtocol
	}
	for _, f := range out.Files {
		if f.Size < 0 {
			return ErrProtocol
		}
	}
	*d = Directory(out)
	return nil
}

func (e *Entry) UnmarshalJSON(data []byte) error {
	type wire Entry
	var out wire
	if json.Unmarshal(data, &out) != nil || !textOK(out.ID) || out.Size < -1 {
		return ErrProtocol
	}
	*e = Entry(out)
	return nil
}

// Identity queries the authenticated provider user's immutable user ID.
func (c *Client) Identity(ctx context.Context) (Identity, error) {
	var out struct {
		Type   string `json:"type"`
		UserID string `json:"userid"`
	}
	if err := c.api(ctx, "identity", http.MethodPost, "/api/eacp/v1/user/get", struct{}{}, &out); err != nil {
		return Identity{}, err
	}
	if out.Type != "user" || !textOK(out.UserID) || len(out.UserID) > 256 {
		return Identity{}, &Error{Operation: "identity", Status: 200, Kind: ErrProtocol}
	}
	return Identity{ID: out.UserID}, nil
}

// Libraries lists document libraries owned by the current account.
func (c *Client) Libraries(ctx context.Context) ([]Library, error) {
	var out []Library
	if err := c.api(ctx, "libraries", http.MethodGet, "/api/efast/v1/owned-doc-lib", nil, &out); err != nil {
		return nil, err
	}
	for _, lib := range out {
		if !textOK(lib.ID) {
			return nil, &Error{Operation: "libraries", Status: 200, Kind: ErrProtocol}
		}
	}
	return out, nil
}

// PersonalLibrary returns the unique user_doc_lib library for the current account.
func (c *Client) PersonalLibrary(ctx context.Context) (Library, error) {
	libs, err := c.Libraries(ctx)
	if err != nil {
		return Library{}, err
	}
	var match Library
	count := 0
	for _, lib := range libs {
		if lib.Type == "user_doc_lib" {
			match = lib
			count++
		}
	}
	if count == 0 {
		return Library{}, &Error{Operation: "personal-library", Status: 200, Kind: ErrNotFound}
	}
	if count > 1 {
		return Library{}, &Error{Operation: "personal-library", Status: 200, Kind: ErrProtocol}
	}
	return match, nil
}

// Quota returns the account's allocated and used storage bytes.
func (c *Client) Quota(ctx context.Context) (Quota, error) {
	var out struct {
		Allocated *int64 `json:"allocated"`
		Used      *int64 `json:"used"`
	}
	if err := c.api(ctx, "quota", http.MethodGet, "/api/efast/v1/quota/user", nil, &out); err != nil {
		return Quota{}, err
	}
	if out.Allocated == nil || out.Used == nil || *out.Allocated < 0 || *out.Used < 0 {
		return Quota{}, &Error{Operation: "quota", Status: 200, Kind: ErrProtocol}
	}
	return Quota{Allocated: *out.Allocated, Used: *out.Used}, nil
}

// CreateDirectory creates a subdirectory under parent.
func (c *Client) CreateDirectory(ctx context.Context, parent, name string) (string, error) {
	if !textOK(parent) || !nameOK(name) {
		return "", ErrInput
	}
	var out struct {
		ID string `json:"docid"`
	}
	if err := c.api(ctx, "dir/create", http.MethodPost, "/api/efast/v1/dir/create", map[string]any{"docid": parent, "name": name, "ondup": 1}, &out); err != nil {
		return "", err
	}
	if !textOK(out.ID) {
		return "", &Error{Operation: "dir/create", Status: 200, Kind: ErrProtocol}
	}
	return out.ID, nil
}

// List lists entries in dirID.
func (c *Client) List(ctx context.Context, dirID string) (Directory, error) {
	var out Directory
	if !textOK(dirID) {
		return out, ErrInput
	}
	err := c.api(ctx, "dir/list", http.MethodPost, "/api/efast/v1/dir/list", map[string]any{"docid": dirID, "by": "name", "sort": "asc"}, &out)
	return out, err
}

// ListPage lists a bounded page of entries in dirID.
func (c *Client) ListPage(ctx context.Context, dirID string, start, limit int) (Directory, error) {
	var out Directory
	if !textOK(dirID) || start < 0 || limit < 1 || limit > 1000 {
		return out, ErrInput
	}
	err := c.api(ctx, "dir/list", http.MethodPost, "/api/efast/v1/dir/list", map[string]any{"docid": dirID, "by": "name", "sort": "asc", "start": start, "limit": limit}, &out)
	return out, err
}

// Lookup scans dirID a page at a time for an exact child name, stopping on a
// match and rejecting servers that ignore pagination offsets.
func (c *Client) Lookup(ctx context.Context, dirID, name string, isDir bool) (Entry, error) {
	const limit = 100
	var previous string
	for start := 0; ; start += limit {
		d, err := c.ListPage(ctx, dirID, start, limit)
		if err != nil {
			return Entry{}, err
		}
		if name == "" {
			return Entry{}, nil
		}
		entries := d.Files
		if isDir {
			entries = d.Directories
		}
		for _, v := range entries {
			if v.Name == name && v.ID != "" {
				return v, nil
			}
		}
		if len(d.Files)+len(d.Directories) < limit {
			return Entry{}, ErrNotFound
		}
		var first string
		if len(d.Directories) > 0 {
			first = d.Directories[0].ID
		} else {
			first = d.Files[0].ID
		}
		if first == previous {
			return Entry{}, &Error{Operation: "dir/list", Status: 200, Kind: ErrProtocol}
		}
		previous = first
	}
}

// FileInfo resolves file metadata by stable object ID.
func (c *Client) FileInfo(ctx context.Context, objectID string) (FileMetadata, error) {
	if !objectIdentityPattern.MatchString(objectID) {
		return FileMetadata{}, ErrInput
	}
	var out struct {
		ID         string `json:"object_id"`
		DocumentID string `json:"doc_id"`
		Name       string `json:"name"`
		Revision   string `json:"rev"`
		Size       *int64 `json:"size"`
		Type       string `json:"type"`
		Library    struct {
			ID string `json:"id"`
		} `json:"doc_lib"`
	}
	if err := c.api(ctx, "file-info", http.MethodGet, "/api/efast/v2/items/"+url.PathEscape(objectID)+"/all", nil, &out); err != nil {
		return FileMetadata{}, err
	}
	if out.ID != objectID || out.Type != "file" || !textOK(out.DocumentID) || !textOK(out.Name) || !textOK(out.Revision) || out.Size == nil || *out.Size < 0 || !textOK(out.Library.ID) {
		return FileMetadata{}, &Error{Operation: "file-info", Status: 200, Kind: ErrProtocol}
	}
	return FileMetadata{
		ObjectID:   objectID,
		DocumentID: out.DocumentID,
		Name:       out.Name,
		Revision:   out.Revision,
		Size:       *out.Size,
		LibraryID:  out.Library.ID,
	}, nil
}

// Delete moves a file to the recycle bin.
func (c *Client) Delete(ctx context.Context, docID string) error {
	if !textOK(docID) {
		return ErrInput
	}
	return c.api(ctx, "file/delete", http.MethodPost, "/api/efast/v1/file/delete", map[string]any{"docid": docID}, nil)
}

// RecycleBin lists one explicit page of recycled items under rootID.
func (c *Client) RecycleBin(ctx context.Context, rootID string, start, limit int) (Directory, error) {
	var out Directory
	if !textOK(rootID) || start < 0 || limit < 1 || limit > 1000 {
		return out, ErrInput
	}
	err := c.api(ctx, "recycle/list", http.MethodPost, "/api/efast/v1/recycle/list", map[string]any{"docid": rootID, "by": "time", "sort": "desc", "start": start, "limit": limit}, &out)
	return out, err
}

// Purge permanently deletes an item from the recycle bin.
func (c *Client) Purge(ctx context.Context, docID string) error {
	if !textOK(docID) {
		return ErrInput
	}
	return c.api(ctx, "recycle/delete", http.MethodPost, "/api/efast/v1/recycle/delete", map[string]any{"docid": docID}, nil)
}
