package api

import (
	"time"
)

// Folder is one folder of a project's tree, which every environment of the
// project shares; each environment keeps its own secrets inside it.
type Folder struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Path      string  `json:"path"`
	ParentID  *string `json:"parentId"`
	ProjectID string  `json:"projectId"`
	// Description is optional, as Infisical has.
	Description string `json:"description"`
	// SecretCount and FolderCount are this folder's own direct children,
	// not its whole subtree. SecretCount spans every environment and counts
	// only the secrets the caller may describe.
	SecretCount int       `json:"secretCount"`
	FolderCount int       `json:"folderCount"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// FolderFilter is what a folder listing covers: the folders under Path, and
// with Recursive everything beneath them too, narrowed to the names that
// contain Search.
type FolderFilter struct {
	Path      string
	Recursive bool
	Search    string
}

// UpdateFolderRequest is a folder update, a rename and/or a move: a nil field
// leaves it alone.
type UpdateFolderRequest struct {
	Name        *string
	Description *string
	ParentPath  *string
}

func (p UpdateFolderRequest) body() map[string]any {
	body := map[string]any{}
	if p.Name != nil {
		body["name"] = *p.Name
	}
	if p.Description != nil {
		body["description"] = *p.Description
	}
	if p.ParentPath != nil {
		body["parentPath"] = *p.ParentPath
	}
	return body
}
