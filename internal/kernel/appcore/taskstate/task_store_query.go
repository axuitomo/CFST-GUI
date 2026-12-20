package taskstate

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/contracts"
	"github.com/axuitomo/CFST-GUI/internal/kernel/appcore/probe"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func (store *TaskStore) QueryResults(taskID string, request contracts.TaskResultsRequest) (contracts.TaskResultsPage, error) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return contracts.TaskResultsPage{}, nil
	}
	path := store.ResultsPath(taskID)
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return contracts.TaskResultsPage{}, nil
		}
		return contracts.TaskResultsPage{}, err
	}
	if contracts.MaxTaskResultsBytes > 0 && info.Size() > contracts.MaxTaskResultsBytes {
		return contracts.TaskResultsPage{}, errors.New(i18n.Textf("任务结果超过 %d 字节上限", "Task results exceed the %d-byte limit.", contracts.MaxTaskResultsBytes))
	}
	rows, err := store.cachedTaskResultRows(path, info)
	if err != nil {
		return contracts.TaskResultsPage{}, err
	}
	if rows == nil {
		return contracts.TaskResultsPage{}, nil
	}
	page := probe.PageTaskResults(rows, request)
	page.Found = true
	return page, nil
}

// cachedTaskResultRows decodes the results file once and reuses the rows while
// the file is unchanged, so paging does not re-parse and re-sort the whole set.
func (store *TaskStore) cachedTaskResultRows(path string, info os.FileInfo) ([]contracts.ProbeResultRow, error) {
	store.mu.Lock()
	if store.resultsPath == path && store.resultsSize == info.Size() && store.resultsMod.Equal(info.ModTime()) {
		rows := store.results
		store.mu.Unlock()
		return rows, nil
	}
	store.mu.Unlock()

	rows, err := readTaskResultRows(path, contracts.MaxTaskResultsBytes)
	if err != nil || rows == nil {
		return rows, err
	}
	store.mu.Lock()
	store.resultsPath = path
	store.resultsSize = info.Size()
	store.resultsMod = info.ModTime()
	store.results = rows
	store.mu.Unlock()
	return rows, nil
}

// invalidateResultsCache drops the decoded rows cached for path.
func (store *TaskStore) invalidateResultsCache(path string) {
	store.mu.Lock()
	if store.resultsPath == path {
		store.resultsPath = ""
		store.resultsSize = 0
		store.resultsMod = time.Time{}
		store.results = nil
	}
	store.mu.Unlock()
}

func queryTaskResultsFromJSONLimited(path string, request contracts.TaskResultsRequest, limit int64) (contracts.TaskResultsPage, error) {
	rows, err := readTaskResultRows(path, limit)
	if err != nil {
		return contracts.TaskResultsPage{}, err
	}
	if rows == nil {
		return contracts.TaskResultsPage{}, nil
	}
	page := probe.PageTaskResults(rows, request)
	page.Found = true
	return page, nil
}

// readTaskResultRows decodes the results JSON array and returns nil rows when
// the file does not exist.
func readTaskResultRows(path string, limit int64) ([]contracts.ProbeResultRow, error) {
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if limit > 0 && info.Size() > limit {
		return nil, errors.New(i18n.Textf("任务结果超过 %d 字节上限", "Task results exceed the %d-byte limit.", limit))
	}
	reader := io.Reader(file)
	if limit > 0 {
		reader = io.LimitReader(file, limit+1)
	}
	decoder := json.NewDecoder(reader)
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	delim, ok := token.(json.Delim)
	if !ok || delim != '[' {
		return nil, errors.New(i18n.Text("任务结果不是 JSON 数组", "Task results are not a JSON array."))
	}

	rows := make([]contracts.ProbeResultRow, 0)
	for decoder.More() {
		var row contracts.ProbeResultRow
		if err := decoder.Decode(&row); err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	token, err = decoder.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok = token.(json.Delim); !ok || delim != ']' {
		return nil, errors.New(i18n.Text("任务结果 JSON 数组未正确结束", "Task results JSON array did not close properly."))
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err != nil {
			return nil, err
		}
		return nil, errors.New(i18n.Text("任务结果 JSON 存在多余内容", "Task results JSON contains trailing data."))
	}
	return rows, nil
}
