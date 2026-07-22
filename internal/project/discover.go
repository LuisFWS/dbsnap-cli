package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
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
	var frameworkRoot string
	var framework Framework
	var fallbackRoot string
	var projectFile string
	for {
		laravel := fileExists(filepath.Join(directory, "artisan"))
		prisma := fileExists(filepath.Join(directory, "prisma", "schema.prisma")) || hasPrismaConfig(directory)
		if frameworkRoot == "" && (laravel || prisma) {
			frameworkRoot = directory
			if laravel {
				framework = FrameworkLaravel
			} else {
				framework = FrameworkPrisma
			}
		}
		if fallbackRoot == "" && hasProjectMarker(directory) {
			fallbackRoot = directory
		}
		candidateProjectFile := filepath.Join(directory, ".dbsync.yml")
		if projectFile == "" && fileExists(candidateProjectFile) {
			projectFile = candidateProjectFile
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			break
		}
		directory = parent
	}
	root := frameworkRoot
	if root == "" {
		root = fallbackRoot
	}
	if root == "" && projectFile != "" {
		root = filepath.Dir(projectFile)
	}
	if root == "" {
		return Context{}, errors.New("project not identified; run dbs init from a Laravel or Prisma project")
	}
	env, err := readEnv(filepath.Join(root, ".env"))
	if err != nil {
		return Context{}, fmt.Errorf("read project environment: %w", err)
	}
	if framework == "" {
		framework = inferFramework(env)
	}
	if projectFile == "" {
		projectFile = filepath.Join(root, ".dbsync.yml")
	}
	return Context{Root: root, Framework: framework, Env: env, ProjectFile: projectFile}, nil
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

func hasProjectMarker(directory string) bool {
	for _, name := range []string{".dbsync.yml", ".env", "artisan", "composer.json", "package.json"} {
		if fileExists(filepath.Join(directory, name)) {
			return true
		}
	}
	return fileExists(filepath.Join(directory, "prisma", "schema.prisma")) || hasPrismaConfig(directory)
}

func inferFramework(env map[string]string) Framework {
	if env["DB_CONNECTION"] != "" {
		return FrameworkLaravel
	}
	if env["DATABASE_URL"] != "" {
		return FrameworkPrisma
	}
	return FrameworkUnknown
}

func readEnv(path string) (map[string]string, error) {
	values, err := godotenv.Read(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	return values, nil
}
