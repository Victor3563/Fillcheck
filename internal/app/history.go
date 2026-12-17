package app

import (
	"fmt"
	"path/filepath"

	"github.com/Victor3563/Fillcheck/internal/config"
	"github.com/Victor3563/Fillcheck/internal/runstore"
)

// inputData keeps the original file identities separate from the paths opened by the parser.
type inputData struct {
	files []runstore.DataFile
	paths config.Data
}

func prepareData(root string, data config.Data, saved *runstore.Saved) (inputData, error) {
	if saved != nil {
		return replayData(*saved)
	}
	msg, err := runstore.HashFile(roleMessage, data.Message)
	if err != nil {
		return inputData{}, err
	}
	ob, err := runstore.HashFile(roleOrderbook, data.Orderbook)
	if err != nil {
		return inputData{}, err
	}
	return locateFiles(root, []runstore.DataFile{msg, ob}, runstore.DataFile.Archive)
}

func replayData(saved runstore.Saved) (inputData, error) {
	m := saved.Manifest
	id, err := runstore.ComputeID(m)
	if err != nil {
		return inputData{}, err
	}
	if id != m.RunID {
		return inputData{}, fmt.Errorf("%w: run ID does not match the saved conditions", runstore.ErrManifest)
	}
	files := m.DataFiles
	if len(files) != 2 || files[0].Role != roleMessage || files[1].Role != roleOrderbook ||
		files[0].Path != m.Test.Data.Message || files[1].Path != m.Test.Data.Orderbook {
		return inputData{}, fmt.Errorf("%w: expected the configured message and orderbook files", runstore.ErrManifest)
	}
	return locateFiles(filepath.Join(saved.Dir, ".."), files, runstore.DataFile.ReplayPath)
}

func locateFiles(root string, files []runstore.DataFile, locate func(runstore.DataFile, string) (string, error)) (inputData, error) {
	msg, err := locate(files[0], root)
	if err != nil {
		return inputData{}, err
	}
	ob, err := locate(files[1], root)
	if err != nil {
		return inputData{}, err
	}
	return inputData{files: files, paths: config.Data{Message: msg, Orderbook: ob}}, nil
}
