package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fatalistix/terminal-file-explorer/internal/model"
)

type StateHolder struct {
	state model.State
}

func NewStateHolder(startPath string) (*StateHolder, error) {
	const op = "service.NewStateHolder"

	currentPath, err := normalizePath(startPath)
	if err != nil {
		return nil, fmt.Errorf("%s: unable to normalize path %s: %w", op, startPath, err)
	}

	currentDirEntries, err := readDir(currentPath)
	if err != nil {
		return nil, fmt.Errorf("%s: unable to read directory at %s: %w", op, currentPath, err)
	}

	currentViewContent := &model.DirectoryContent{
		Directory: model.Directory{
			Entries: currentDirEntries,
		},
		SelectedId: 0,
	}

	var previousViewContent model.Content
	if hasParent(currentPath) {
		previousPath := getParent(currentPath)
		previousDirEntries, err := readDir(previousPath)
		if err != nil {
			return nil, fmt.Errorf("%s: unable to read directory at %s: %w", op, previousPath, err)
		}

		currentDirName := getFilename(currentPath)
		previousDirSelectedId := findIdByName(previousDirEntries, currentDirName)
		if previousDirSelectedId == model.NoSelection {
			return nil, fmt.Errorf("%s: unable to find directory %s in parent directory", op, currentDirName)
		}

		previousViewContent = &model.DirectoryContent{
			Directory: model.Directory{
				Entries: previousDirEntries,
			},
			SelectedId: previousDirSelectedId,
		}
	} else {
		previousViewContent = &model.TextContent{
			Text: "No files under ROOT",
		}
	}

	nextViewContent := &model.EmptyContent{}

	state := model.State{
		PrevViewContent: previousViewContent,
		CurrViewContent: currentViewContent,
		NextViewContent: nextViewContent,
		CurrentPath:     currentPath,
	}

	holder := &StateHolder{state: state}
	holder.updateNextViewContent()

	return holder, nil
}

func normalizePath(path string) (string, error) {
	const op = "service.normalizePath"

	normalizedPath, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("%s: unable to convert path %s to absolute: %w", op, path, err)
	}

	if before, ok := strings.CutSuffix(normalizedPath, string(os.PathSeparator)); ok {
		normalizedPath = before
	}

	return normalizedPath, nil
}

func readDir(path string) ([]model.DirectoryEntry, error) {
	const op = "service.readDir"

	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%s: file %s does not exists: %w", op, path, err)
		}
		return nil, fmt.Errorf("%s: error searching file %s: %w", op, path, err)
	}

	if !info.IsDir() {
		return nil, fmt.Errorf("%s: file %s is not a directory", op, path)
	}

	if strings.HasSuffix(path, string(os.PathSeparator)) {
		path = strings.TrimSuffix(path, string(os.PathSeparator))
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, fmt.Errorf("%s: error reading directory %s: %w", op, path, err)
	}

	return mapOsEntriesToModelEntries(entries), nil
}

func hasParent(path string) bool {
	return filepath.Dir(path) != path
}

func getParent(path string) string {
	return filepath.Dir(path)
}

func getFilename(path string) string {
	return filepath.Base(path)
}

func mapOsEntryToModelEntry(osEntry os.DirEntry) model.DirectoryEntry {
	return model.DirectoryEntry{
		Name:  osEntry.Name(),
		IsDir: osEntry.IsDir(),
	}
}

func mapOsEntriesToModelEntries(osEntries []os.DirEntry) []model.DirectoryEntry {
	entries := make([]model.DirectoryEntry, len(osEntries))
	for i, entry := range osEntries {
		entries[i] = mapOsEntryToModelEntry(entry)
	}
	return entries
}

func findIdByName(entries []model.DirectoryEntry, name string) int {
	for i, entry := range entries {
		if entry.Name == name {
			return i
		}
	}

	return model.NoSelection
}

func (h *StateHolder) GetState() model.State {
	return h.state
}

func (h *StateHolder) updateNextViewContent() {
	s, ok := h.state.CurrViewContent.(*model.DirectoryContent)
	if !ok {
		h.state.NextViewContent = &model.EmptyContent{}
		return
	}

	if len(s.Directory.Entries) == 0 {
		h.state.NextViewContent = &model.EmptyContent{}
		return
	}

	selectedEntry := s.Directory.Entries[s.SelectedId]

	if selectedEntry.IsDir {
		// Preview directory contents
		previewPath := filepath.Join(h.state.CurrentPath, selectedEntry.Name)
		previewEntries, err := readDir(previewPath)
		if err != nil {
			h.state.NextViewContent = &model.TextContent{
				Text: "Unable to read directory",
			}
			return
		}

		h.state.NextViewContent = &model.DirectoryContent{
			Directory: model.Directory{
				Entries: previewEntries,
			},
			SelectedId: model.NoSelection,
		}
	} else {
		// Show file info
		h.state.NextViewContent = &model.TextContent{
			Text: "File: " + selectedEntry.Name,
		}
	}
}

func (h *StateHolder) MoveDown() error {
	s, ok := h.state.CurrViewContent.(*model.DirectoryContent)
	if !ok {
		return fmt.Errorf("service.MoveDown: unexpected content type")
	}

	s.SelectedId = min(s.SelectedId+1, len(s.Directory.Entries)-1)
	h.updateNextViewContent()
	return nil
}

func (h *StateHolder) MoveUp() error {
	s, ok := h.state.CurrViewContent.(*model.DirectoryContent)
	if !ok {
		return fmt.Errorf("service.MoveUp: unexpected content type")
	}

	s.SelectedId = max(s.SelectedId-1, 0)
	h.updateNextViewContent()
	return nil
}

func (h *StateHolder) Select() error {
	s, ok := h.state.CurrViewContent.(*model.DirectoryContent)
	if !ok {
		return fmt.Errorf("service.Select: unexpected content type")
	}

	selectedEntry := s.Directory.Entries[s.SelectedId]
	if !selectedEntry.IsDir {
		// Don't navigate into files
		return nil
	}

	h.state.PrevViewContent = s
	h.state.CurrentPath = filepath.Join(h.state.CurrentPath, selectedEntry.Name)

	currDirEntries, err := readDir(h.state.CurrentPath)
	if err != nil {
		return fmt.Errorf("service.Select: %w", err)
	}

	content := &model.DirectoryContent{
		Directory: model.Directory{
			Entries: currDirEntries,
		},
		SelectedId: 0,
	}

	h.state.CurrViewContent = content
	h.updateNextViewContent()
	return nil
}

func (h *StateHolder) GoToPreviousDirectory() error {
	if !hasParent(h.state.CurrentPath) {
		return nil
	}

	h.state.CurrViewContent = h.state.PrevViewContent
	h.state.CurrentPath = getParent(h.state.CurrentPath)

	prevDirPath := getParent(h.state.CurrentPath)
	prevDirEntries, err := readDir(prevDirPath)
	if err != nil {
		return fmt.Errorf("service.GoToPreviousDirectory: %w", err)
	}

	prevDirName := getFilename(h.state.CurrentPath)
	prevDirSelectedId := findIdByName(prevDirEntries, prevDirName)
	if prevDirSelectedId == model.NoSelection {
		return fmt.Errorf("service.GoToPreviousDirectory: unable to find directory %s in parent", prevDirName)
	}

	content := &model.DirectoryContent{
		Directory: model.Directory{
			Entries: prevDirEntries,
		},
		SelectedId: prevDirSelectedId,
	}

	h.state.PrevViewContent = content
	h.updateNextViewContent()
	return nil
}
