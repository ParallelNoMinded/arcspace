package main

import (
	"context"
	"encoding/json"
	"net/http"

	"arcspace/backend/internal/api"
)

func handleListDir() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Query().Get("path")
		if path == "" {
			path = "."
		}
		raw, _ := json.Marshal(map[string]string{"path": path})
		result, err := builtinListDir(context.Background(), raw)
		if err != nil {
			api.JSONError(w, "list_dir failed", http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(result)
	}
}

func handleReadFile() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Query().Get("path")
		if path == "" {
			api.JSONError(w, "path is required", http.StatusBadRequest)
			return
		}
		raw, _ := json.Marshal(map[string]string{"path": path})
		result, err := builtinReadFile(context.Background(), raw)
		if err != nil {
			api.JSONError(w, "read_file failed", http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(result)
	}
}

func handleGrepSearch() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pattern := r.URL.Query().Get("pattern")
		include := r.URL.Query().Get("include")
		if pattern == "" {
			api.JSONError(w, "pattern is required", http.StatusBadRequest)
			return
		}
		args := map[string]string{"pattern": pattern}
		if include != "" {
			args["include"] = include
		}
		raw, _ := json.Marshal(args)
		result, err := builtinGrepSearch(context.Background(), raw)
		if err != nil {
			api.JSONError(w, "grep_search failed", http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(result)
	}
}

func handleWriteFile() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			api.JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var args writeFileArgs
		if err := json.NewDecoder(r.Body).Decode(&args); err != nil {
			api.JSONError(w, "invalid body", http.StatusBadRequest)
			return
		}
		raw, _ := json.Marshal(args)
		result, err := builtinWriteFile(context.Background(), raw)
		if err != nil {
			api.JSONError(w, "write_file failed", http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(result)
	}
}

func handleCreateDir() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			api.JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var args createDirArgs
		if err := json.NewDecoder(r.Body).Decode(&args); err != nil {
			api.JSONError(w, "invalid body", http.StatusBadRequest)
			return
		}
		raw, _ := json.Marshal(args)
		result, err := builtinCreateDir(context.Background(), raw)
		if err != nil {
			api.JSONError(w, "create_dir failed", http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(result)
	}
}

func handleRename() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			api.JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var args renameArgs
		if err := json.NewDecoder(r.Body).Decode(&args); err != nil {
			api.JSONError(w, "invalid body", http.StatusBadRequest)
			return
		}
		raw, _ := json.Marshal(args)
		result, err := builtinRename(context.Background(), raw)
		if err != nil {
			api.JSONError(w, "rename failed", http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(result)
	}
}

func handleDelete() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			api.JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var args deleteArgs
		if err := json.NewDecoder(r.Body).Decode(&args); err != nil {
			api.JSONError(w, "invalid body", http.StatusBadRequest)
			return
		}
		raw, _ := json.Marshal(args)
		result, err := builtinDelete(context.Background(), raw)
		if err != nil {
			api.JSONError(w, "delete failed", http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(result)
	}
}
