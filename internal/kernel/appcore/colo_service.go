package appcore

import (
	"context"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/probe/colodict"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
)

func (s *Service) invokeColoStatus(payloadJSON string) CommandResult {
	if _, err := decodeCommandObject(payloadJSON); err != nil {
		return NewCommandResult("COLO_DICTIONARY_STATUS_FAILED", nil, err.Error(), false, nil, nil)
	}
	status, err := colodict.StatusForPaths(s.ColoPaths())
	if err != nil {
		return NewCommandResult("COLO_DICTIONARY_STATUS_FAILED", nil, err.Error(), false, nil, nil)
	}
	return NewCommandResult("COLO_DICTIONARY_STATUS_READY", status, "COLO dictionary status read.", true, nil, nil)
}

func (s *Service) invokeColoUpdate(payloadJSON string) CommandResult {
	payload, err := decodeCommandObject(payloadJSON)
	if err != nil {
		return NewCommandResult("COLO_DICTIONARY_UPDATE_FAILED", nil, err.Error(), false, nil, nil)
	}
	sourceURL := strings.TrimSpace(stringValue(firstNonNil(payload["source_url"], payload["sourceUrl"]), colodict.DefaultGeofeedURL))
	if sourceURL != "" {
		if _, err := httpclient.ValidateEndpointURL(sourceURL, true); err != nil {
			return NewCommandResult("COLO_DICTIONARY_UPDATE_FAILED", nil, err.Error(), false, nil, nil)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), coloDictionaryWarmupTimeout)
	defer cancel()
	client := s.nonStageHTTPClient()
	result, err := colodict.Update(ctx, colodict.UpdateOptions{
		Client:    client,
		Paths:     s.ColoPaths(),
		SourceURL: sourceURL,
	})
	if err != nil {
		return NewCommandResult("COLO_DICTIONARY_UPDATE_FAILED", nil, err.Error(), false, nil, nil)
	}
	return NewCommandResult("COLO_DICTIONARY_UPDATE_OK", result.Status, "COLO source dictionary updated.", true, nil, result.Warnings)
}

func (s *Service) invokeColoProcess(payloadJSON string) CommandResult {
	if _, err := decodeCommandObject(payloadJSON); err != nil {
		return NewCommandResult("COLO_DICTIONARY_PROCESS_FAILED", nil, err.Error(), false, nil, nil)
	}
	result, err := colodict.Process(colodict.UpdateOptions{Paths: s.ColoPaths()})
	if err != nil {
		return NewCommandResult("COLO_DICTIONARY_PROCESS_FAILED", nil, err.Error(), false, nil, nil)
	}
	s.clearColoDictionaryFailure()
	return NewCommandResult("COLO_DICTIONARY_PROCESS_OK", result.Status, "COLO dictionary processed.", true, nil, result.Warnings)
}
