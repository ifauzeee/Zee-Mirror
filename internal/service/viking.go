package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"zee-mirror/internal/domain"
	"zee-mirror/pkg/i18n"
	"zee-mirror/pkg/utils"

	tgbotapi "github.com/OvyFlash/telegram-bot-api"
)

const (
	VikingAPIUrl = "https://vikingfile.com/api"
)

type VikingUploadInitResponse struct {
	UploadID    string   `json:"uploadId"`
	Key         string   `json:"key"`
	URLs        []string `json:"urls"`
	PartSize    int64    `json:"partSize"`
	NumberParts int      `json:"numberParts"`
}

type VikingCompleteResponse struct {
	Name string `json:"name"`
	Size string `json:"size"`
	Hash string `json:"hash"`
	URL  string `json:"url"`
}

type VikingErrorResponse struct {
	Error string `json:"error"`
}

func (s *BotService) HandleViking(message *tgbotapi.Message, args string) {
	lang := s.GetUserLanguage(message.From.ID)
	url, zip, unzip, password, quality, name, _, _ := utils.ParseFlags(args)
	var fileName string

	if name != "" {
		fileName = name
	}

	if message.ReplyToMessage != nil {
		fileID, _, _ := s.ExtractFileFromReply(message.ReplyToMessage)
		if fileID != "" {
			s.Reply(message, i18n.Pick(lang, "❌ *Error*\n\nUpload ke Viking dari file yang di\\-reply belum didukung, gunakan URL\\.", "❌ *Error*\n\nViking cannot upload a file you reply to yet, please give a URL\\."))
			return
		}
	}

	if url != "" {
		if fileName == "" {
			fileName = utils.GetFileNameFromURL(url)
		}

		replyID := 0
		if message.ReplyToMessage != nil {
			replyID = message.ReplyToMessage.MessageID
		}

		task, err := s.TaskManager.CreateTask(NewTask{
			Type: TypeViking, URL: url, FileName: fileName, Zip: zip, Unzip: unzip, Password: password, Quality: quality,
			ChatID: message.Chat.ID, MessageID: message.MessageID, ReplyID: replyID, UserID: message.From.ID,
		})
		if err != nil {
			s.HandleCreateTaskError(message.Chat.ID, message.MessageID, message.From.ID, err)
			return
		}
		s.UpdateSharedDashboard(message.Chat.ID, true)
		s.HandleAutoDelete(task)
		slog.Info("Viking task created", "taskID", task.ID, "url", url)
		return
	}

	msg := tgbotapi.NewMessage(message.Chat.ID, i18n.Pick(lang, "❌ *Error*\n\nBerikan URL untuk di\\-upload ke ViKiNG FiLE\\.", "❌ *Error*\n\nGive the URL to upload to ViKiNG FiLE\\."))
	msg.ParseMode = MarkdownV2
	_, _ = s.Send(msg)
}

func (s *BotService) UploadToViking(task *Task) error {
	task.SetStatus(StatusUploading)
	task.Update(func() {
		task.Progress = 0
		task.UploadedSize = 0
	})
	s.updateTaskStatus(task)

	filePath := task.LocalPath
	if filePath == "" {
		return fmt.Errorf("%w: no file to upload", domain.ErrInvalidInput)
	}

	info, err := os.Stat(filePath)
	if err != nil {
		return fmt.Errorf("%w: failed to stat file: %w", domain.ErrStorage, err)
	}

	fileSize := info.Size()
	if fileSize == 0 {
		return fmt.Errorf("%w: file is empty", domain.ErrInvalidInput)
	}

	slog.Info("Initiating Viking upload", "taskID", task.ID, "size", fileSize)
	initResp, err := s.vikingGetUploadURL(task.Ctx, fileSize)
	if err != nil {
		return fmt.Errorf("%w: failed to get upload url: %w", domain.ErrExternal, err)
	}

	if initResp.NumberParts < 1 || len(initResp.URLs) != initResp.NumberParts {
		return fmt.Errorf("%w: got %d upload urls for %d parts", domain.ErrExternal, len(initResp.URLs), initResp.NumberParts)
	}

	file, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("%w: failed to open file: %w", domain.ErrStorage, err)
	}
	defer file.Close()

	partsETags := make([]string, initResp.NumberParts)

	var wg sync.WaitGroup
	errChan := make(chan error, initResp.NumberParts)
	sem := make(chan struct{}, 5)

	var uploadedBytes int64
	var mu sync.Mutex

	for i, partURL := range initResp.URLs {
		partNum := i

		wg.Add(1)
		sem <- struct{}{}

		go func(pNum int, pURL string) {
			defer wg.Done()
			defer func() { <-sem }()

			offset := int64(pNum) * initResp.PartSize
			size := initResp.PartSize
			if offset+size > fileSize {
				size = fileSize - offset
			}

			sectionReader := io.NewSectionReader(file, offset, size)

			etag, errUpload := s.vikingUploadPart(task.Ctx, pURL, sectionReader, size)
			if errUpload != nil {
				errChan <- fmt.Errorf("%w: part %d failed: %w", domain.ErrExternal, pNum+1, errUpload)
				return
			}
			partsETags[pNum] = etag

			mu.Lock()
			uploadedBytes += size
			task.Update(func() {
				task.UploadedSize = uploadedBytes
				task.Progress = float64(uploadedBytes) / float64(fileSize) * 100
			})
			mu.Unlock()

			if pNum%2 == 0 {
				s.updateTaskStatus(task)
			}
		}(partNum, partURL)
	}

	wg.Wait()
	close(errChan)

	if len(errChan) > 0 {
		return <-errChan
	}

	slog.Info("Completing Viking upload", "taskID", task.ID)

	completeResp, err := s.vikingCompleteUpload(task.Ctx, initResp.Key, initResp.UploadID, partsETags, task.FileName, s.Config.VikingUserHash)
	if err != nil {
		return fmt.Errorf("%w: failed to complete upload: %w", domain.ErrExternal, err)
	}

	task.Update(func() {
		task.RemoteURL = completeResp.URL
		task.RemotePath = "viking://" + completeResp.Hash
		task.Progress = 100
	})

	return nil
}

func (s *BotService) vikingGetUploadURL(ctx context.Context, size int64) (*VikingUploadInitResponse, error) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	if err := writer.WriteField("size", fmt.Sprintf("%d", size)); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", VikingAPIUrl+"/get-upload-url", body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("status %d: %s", resp.StatusCode, string(body))
	}

	var res VikingUploadInitResponse
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return nil, err
	}
	return &res, nil
}

func (s *BotService) vikingUploadPart(ctx context.Context, url string, reader io.Reader, size int64) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "PUT", url, reader)
	if err != nil {
		return "", err
	}
	req.ContentLength = size

	client := &http.Client{Timeout: 30 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return "", fmt.Errorf("status %d", resp.StatusCode)
	}

	etag := resp.Header.Get("ETag")
	if etag == "" {
		etag = resp.Header.Get("Etag")
	}

	etag = strings.Trim(etag, "\"")

	return etag, nil
}

func (s *BotService) vikingCompleteUpload(ctx context.Context, key, uploadID string, parts []string, name, userHash string) (*VikingCompleteResponse, error) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	if err := writer.WriteField("key", key); err != nil {
		return nil, err
	}
	if err := writer.WriteField("uploadId", uploadID); err != nil {
		return nil, err
	}
	if err := writer.WriteField("name", name); err != nil {
		return nil, err
	}
	if userHash != "" {
		if err := writer.WriteField("user", userHash); err != nil {
			return nil, err
		}
	} else {
		if err := writer.WriteField("user", ""); err != nil {
			return nil, err
		}
	}

	for i, etag := range parts {
		partNum := i + 1
		if err := writer.WriteField(fmt.Sprintf("parts[%d][PartNumber]", i), fmt.Sprintf("%d", partNum)); err != nil {
			return nil, err
		}
		if err := writer.WriteField(fmt.Sprintf("parts[%d][ETag]", i), etag); err != nil {
			return nil, err
		}
	}

	if err := writer.Close(); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", VikingAPIUrl+"/complete-upload", body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	client := &http.Client{Timeout: 1 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	responseBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("status %d: %s", resp.StatusCode, string(responseBody))
	}

	var res VikingCompleteResponse
	if err := json.Unmarshal(responseBody, &res); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w | body: %s", err, string(responseBody))
	}

	return &res, nil
}
