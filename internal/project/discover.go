package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Framework string

const (
	FrameworkLaravel Framework = "laravel"
	FrameworkPrisma  Framework = "prisma"
	FrameworkUnknown Framework = "unknown"
)

type Context struct {
	Root        string
	Framework   Framework
	Env         map[string]string
	ProjectFile string
}

func Discover(start string) (Context, error) {
	directory := filepath.Clean(start)
	for {
		context, found, err := inspectDirectory(directory)
		if err != nil {
			return Context{}, err
		}
		if found {
			return context, nil
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			break
		}
		directory = parent
	}
	return Context{}, errors.New("project not identified; run dbs init from a Laravel or Prisma project")
}

func inspectDirectory(directory string) (Context, bool, error) {
	projectFile := filepath.Join(directory, ".dbsync.yml")
	laravel := fileExists(filepath.Join(directory, "artisan"))
	prisma := fileExists(filepath.Join(directory, "prisma", "schema.prisma")) || hasPrismaConfig(directory)
	if !fileExists(projectFile) && !laravel && !prisma {
		return Context{}, false, nil
	}
	framework := FrameworkUnknown
	switch {
	case laravel:
		framework = FrameworkLaravel
	case prisma:
		framework = FrameworkPrisma
	}
	env, err := readEnv(filepath.Join(directory, ".env"))
	if err != nil {
		return Context{}, false, fmt.Errorf("read project environment: %w", err)
	}
	return Context{Root: directory, Framework: framework, Env: env, ProjectFile: projectFile}, true, nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func hasPrismaConfig(directory string) bool {
	for _, name := range []string{"prisma.config.ts", "prisma.config.js", "prisma.config.mjs"} {
		if fileExists(filepath.Join(directory, name)) {
			return true
		}
	}
	return false
}

func readEnv(path string) (map[string]string, error) {
	values := make(map[string]string)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return values, nil
	}
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, found := strings.Cut(line, "=")
		if !found || strings.TrimSpace(key) == "" {
			continue
		}
		value = strings.TrimSpace(value)
		values[strings.TrimSpace(key)] = strings.Trim(value, "\"'")
	}
	return values, nil
}
