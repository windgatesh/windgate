package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/windgatesh/windgate/internal/core/plugin"
)

const (
	usage      = "usage:\n  pluginkit check <plugin folder>...\n  pluginkit review <old plugins folder> <new plugins folder>\n  pluginkit build <plugins folder> <output folder>\n  pluginkit pack <plugin folder, .vsix or .json> <output.zip>"
	folderPerm = 0o755
	filePerm   = 0o644
)

var errUsage = errors.New(usage)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	switch {
	case len(args) > 1 && args[0] == "check":
		return check(args[1:])
	case len(args) == 3 && args[0] == "review":
		return review(args[1], args[2])
	case len(args) == 3 && args[0] == "build":
		return build(args[1], args[2])
	case len(args) == 3 && args[0] == "pack":
		return pack(args[1], args[2])
	}

	return errUsage
}

func check(folders []string) error {
	var failures []error

	for _, folder := range folders {
		read, err := readFolder(folder)

		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", folder, err))
			continue
		}

		fmt.Printf("%s %s is ready\n", read.Manifest.ID, read.Manifest.Version)
	}

	return errors.Join(failures...)
}

func build(source, target string) error {
	entries, err := os.ReadDir(source)

	if err != nil {
		return err
	}

	var packs []plugin.Package

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		read, err := readFolder(filepath.Join(source, entry.Name()))

		if err != nil {
			return fmt.Errorf("%s: %w", entry.Name(), err)
		}

		packs = append(packs, read)
	}

	withdrawn, err := readWithdrawn(source)

	if err != nil {
		return err
	}

	index, archives, err := plugin.BuildIndex(packs, withdrawn)

	if err != nil {
		return err
	}

	archives[plugin.IndexFile] = index

	for name, data := range archives {
		if err := write(filepath.Join(target, filepath.FromSlash(name)), data); err != nil {
			return err
		}
	}

	fmt.Printf("%d plugins in %s\n", len(packs), target)
	return nil
}

func pack(source, target string) error {
	read, err := readSource(source)

	if err != nil {
		return err
	}

	data, err := read.Zip()

	if err != nil {
		return err
	}

	return write(target, data)
}

func write(name string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), folderPerm); err != nil {
		return err
	}

	return os.WriteFile(name, data, filePerm)
}

func readSource(source string) (plugin.Package, error) {
	info, err := os.Stat(source)

	if err != nil {
		return plugin.Package{}, err
	}

	if info.IsDir() {
		return readFolder(source)
	}

	data, err := os.ReadFile(source)

	if err != nil {
		return plugin.Package{}, err
	}

	return plugin.ReadPackage(source, data)
}

func readFolder(folder string) (plugin.Package, error) {
	absolute, err := filepath.Abs(folder)

	if err != nil {
		return plugin.Package{}, err
	}

	files := map[string][]byte{}
	err = filepath.WalkDir(absolute, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		if !entry.Type().IsRegular() {
			return fmt.Errorf("%s isn't a regular file", entry.Name())
		}

		relative, err := filepath.Rel(absolute, name)

		if err != nil || strings.HasPrefix(relative, ".") {
			return err
		}

		data, err := os.ReadFile(name)
		files[filepath.ToSlash(relative)] = data
		return err
	})

	if err != nil {
		return plugin.Package{}, err
	}

	read, err := plugin.NewPackage(files)

	if err != nil {
		return plugin.Package{}, err
	}

	if read.Manifest.ID != filepath.Base(absolute) {
		return plugin.Package{}, fmt.Errorf("the folder must be called %s", read.Manifest.ID)
	}

	if _, err := read.Banner(); err != nil {
		return plugin.Package{}, err
	}

	data, err := read.Zip()

	if err != nil {
		return plugin.Package{}, err
	}

	return plugin.ReadPackage(folder+".zip", data)
}
