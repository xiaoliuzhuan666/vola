package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	localLibraryGitStageVersion  = "vola.local_library_git_stage/v1"
	maxLocalLibraryGitStageFiles = 200
	localLibraryGitActionStage   = "stage"
	localLibraryGitActionUnstage = "unstage"
)

type localLibraryGitStageRequest struct {
	Paths  []string `json:"paths"`
	Action string   `json:"action"`
}

type localLibraryGitStageResponse struct {
	Version   string                            `json:"version"`
	UpdatedAt string                            `json:"updated_at"`
	Action    string                            `json:"action"`
	Files     []localKnowledgeDocumentGitStatus `json:"files"`
	Warnings  []string                          `json:"warnings,omitempty"`
}

func (s *Server) handleLocalLibraryGitStage(w http.ResponseWriter, r *http.Request) {
	if !s.isLocalMode() {
		respondError(w, http.StatusNotImplemented, ErrCodeUnsupported, "local markdown git staging is only available in local mode")
		return
	}

	var req localLibraryGitStageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		respondError(w, http.StatusBadRequest, ErrCodeBadRequest, "invalid request body")
		return
	}
	action := strings.TrimSpace(req.Action)
	if action != localLibraryGitActionStage && action != localLibraryGitActionUnstage {
		respondValidationError(w, "action", "action must be stage or unstage")
		return
	}
	paths := compactLocalLibraryStrings(req.Paths, maxLocalLibraryGitStageFiles)
	if len(paths) == 0 {
		respondValidationError(w, "paths", "at least one markdown path is required")
		return
	}

	groups := map[string][]string{}
	warnings := []string{}
	for _, pathValue := range paths {
		if !filepath.IsAbs(pathValue) {
			warnings = append(warnings, fmt.Sprintf("%s: path must be absolute", pathValue))
			continue
		}
		if !isMarkdownFilename(filepath.Base(pathValue)) {
			warnings = append(warnings, fmt.Sprintf("%s: only Markdown files can be managed here", pathValue))
			continue
		}
		status := inspectLocalKnowledgeGitStatus(r.Context(), pathValue)
		if status.GitError != "" {
			warnings = append(warnings, fmt.Sprintf("%s: %s", pathValue, status.GitError))
			continue
		}
		if status.GitRoot == "" {
			warnings = append(warnings, fmt.Sprintf("%s: not inside a Git repository", pathValue))
			continue
		}
		if action == localLibraryGitActionStage && status.GitIgnored {
			warnings = append(warnings, fmt.Sprintf("%s: ignored by project Git", pathValue))
			continue
		}
		if action == localLibraryGitActionUnstage && !status.GitStaged {
			continue
		}
		groups[status.GitRoot] = append(groups[status.GitRoot], status.GitRelativePath)
	}

	for root, relPaths := range groups {
		if err := runLocalLibraryGitStageCommand(r.Context(), root, relPaths, action); err != nil {
			warnings = append(warnings, err.Error())
		}
	}

	resp := localLibraryGitStageResponse{
		Version:   localLibraryGitStageVersion,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
		Action:    action,
		Files:     make([]localKnowledgeDocumentGitStatus, 0, len(paths)),
		Warnings:  compactLocalLibraryStrings(warnings, 20),
	}
	for _, pathValue := range paths {
		resp.Files = append(resp.Files, inspectLocalKnowledgeGitStatus(r.Context(), pathValue))
	}
	respondOK(w, resp)
}

func runLocalLibraryGitStageCommand(ctx context.Context, root string, relPaths []string, action string) error {
	if len(relPaths) == 0 {
		return nil
	}
	args := []string{"-C", root}
	if action == localLibraryGitActionStage {
		args = append(args, "add", "--")
	} else {
		args = append(args, "restore", "--staged", "--")
	}
	args = append(args, relPaths...)
	cmd := exec.CommandContext(ctx, "git", args...)
	if output, err := cmd.CombinedOutput(); err != nil {
		if action == localLibraryGitActionUnstage {
			resetArgs := append([]string{"-C", root, "reset", "--"}, relPaths...)
			resetCmd := exec.CommandContext(ctx, "git", resetArgs...)
			if resetOutput, resetErr := resetCmd.CombinedOutput(); resetErr == nil {
				return nil
			} else if len(resetOutput) > 0 {
				return fmt.Errorf("%s: %s", root, strings.TrimSpace(string(resetOutput)))
			}
		}
		message := strings.TrimSpace(string(output))
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("%s: %s", root, message)
	}
	return nil
}
