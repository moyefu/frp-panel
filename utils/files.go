package utils

import (
	"compress/gzip"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/VaalaCat/frp-panel/utils/logger"
	"github.com/failsafe-go/failsafe-go"
	"github.com/failsafe-go/failsafe-go/retrypolicy"
	"github.com/mattn/go-isatty"
	"github.com/schollz/progressbar/v3"
	"go.uber.org/multierr"
)

func EnsureDirectoryExists(filePath string) error {
	directory := filepath.Dir(filePath)

	if _, err := os.Stat(directory); os.IsNotExist(err) {
		err = os.MkdirAll(directory, os.ModePerm)
		if err != nil {
			return err
		}
	}
	return nil
}

func FindExecutableNames(filter func(name string) bool, extraPaths ...string) ([]string, error) {
	pathEnv := os.Getenv("PATH")
	if pathEnv == "" {
		return nil, fmt.Errorf("PATH environment variable is empty")
	}

	var results []string
	seen := make(map[string]struct{})
	var errs error

	pathToCheck := extraPaths
	pathToCheck = append(pathToCheck, filepath.SplitList(pathEnv)...)

	for _, dir := range pathToCheck {
		entries, err := os.ReadDir(dir)
		if err != nil {
			// cannot read this directory at all: skip it silently
			continue
		}

		for _, entry := range entries {
			name := entry.Name()
			if _, dup := seen[name]; dup {
				continue
			}
			if !filter(name) {
				continue
			}

			// We've got a candidate name; try to stat it
			info, err := entry.Info()
			if err != nil {
				// record the error for this matching name
				errs = multierr.Append(errs, err)
				continue
			}

			// skip directories or non‐executable
			if info.IsDir() {
				continue
			}
			if runtime.GOOS != "windows" && info.Mode()&0111 == 0 {
				continue
			}

			results = append(results, path.Join(dir, name))
			seen[name] = struct{}{}
		}
	}

	if len(results) > 0 {
		return results, nil
	}
	if errs != nil {
		// return only the aggregated errors
		return nil, errs
	}
	// no matches and no file‐specific errors
	return nil, nil

}

var (
	TmpFileDir                    = path.Join(os.TempDir(), "vaala-frp-panel-download")
	downloadResponseHeaderTimeout = 60 * time.Second
	downloadIdleTimeout           = 90 * time.Second
	downloadCallbackInterval      = 300 * time.Millisecond
)

// DownloadFile 下载文件到一个临时文件，返回临时文件路径
func DownloadFile(ctx context.Context, url string, proxyUrl string) (string, error) {
	return DownloadFileWithProgress(ctx, url, proxyUrl, nil)
}

func newDownloadClient(proxyUrl string, forceHTTP1 bool) (*http.Client, *http.Transport, error) {
	// 禁用默认总请求超时，改用响应头超时 + 无数据卡死检测，
	// 避免慢速网络下载几十 MB 安装包时被总超时强制掐断并反复重试。
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.ResponseHeaderTimeout = downloadResponseHeaderTimeout
	if forceHTTP1 {
		tr.ForceAttemptHTTP2 = false
		tr.TLSNextProto = make(map[string]func(authority string, c *tls.Conn) http.RoundTripper)
	}
	if len(proxyUrl) > 0 {
		parsedProxy, err := url.Parse(proxyUrl)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid proxy url %q: %w", proxyUrl, err)
		}
		tr.Proxy = http.ProxyURL(parsedProxy)
	}
	return &http.Client{Transport: tr, Timeout: 0}, tr, nil
}

// DownloadFileWithProgress 下载文件到一个临时文件，并通过 onProgress 回调上报已下载字节数与总字节数。
func DownloadFileWithProgress(ctx context.Context, downloadURL string, proxyUrl string, onProgress func(downloaded, total int64)) (string, error) {
	os.MkdirAll(TmpFileDir, 0777)

	tmpPath, err := os.MkdirTemp(TmpFileDir, "downloads")
	if err != nil {
		return "", err
	}

	tmpFileName := generateRandomFileName("download", ".tmp")
	fileFullPath := path.Join(tmpPath, tmpFileName)

	logger.Logger(ctx).Infof("Downloading file from url: %s with proxy: %s", downloadURL, proxyUrl)

	// 进度条：仅在交互式终端展示，避免污染 service 日志
	showProgress := isatty.IsTerminal(os.Stderr.Fd())

	// failsafe-go Retry 策略（参考：https://failsafe-go.dev）
	retryPolicy := retrypolicy.NewBuilder[any]().
		HandleIf(func(_ any, err error) bool { return isRetryableDownloadErr(err) }).
		WithMaxRetries(2). // 总共 3 次尝试
		WithBackoff(500*time.Millisecond, 2*time.Second).
		Build()

	var attempt int
	runAttempt := func() error {
		attempt++
		forceHTTP1 := attempt > 1
		if forceHTTP1 {
			logger.Logger(ctx).Warnf("retrying download (attempt %d) with fresh HTTP/1.1 connection: %s", attempt, downloadURL)
		}
		cli, tr, err := newDownloadClient(proxyUrl, forceHTTP1)
		if err != nil {
			return err
		}
		defer tr.CloseIdleConnections()

		_ = os.Remove(fileFullPath)

		attemptCtx, cancelAttempt := context.WithCancel(ctx)
		defer cancelAttempt()

		var (
			lastActivity atomic.Int64
			stalled      atomic.Bool
			lastSeen     atomic.Int64
			mu           sync.Mutex
			bar          *progressbar.ProgressBar
			lastBytes    int64
			lastReport   time.Time
		)
		lastActivity.Store(time.Now().UnixNano())

		if downloadIdleTimeout > 0 {
			checkInterval := downloadIdleTimeout / 3
			if checkInterval > 5*time.Second {
				checkInterval = 5 * time.Second
			}
			if checkInterval < 20*time.Millisecond {
				checkInterval = 20 * time.Millisecond
			}
			go func() {
				ticker := time.NewTicker(checkInterval)
				defer ticker.Stop()
				for {
					select {
					case <-attemptCtx.Done():
						return
					case now := <-ticker.C:
						last := time.Unix(0, lastActivity.Load())
						if now.Sub(last) >= downloadIdleTimeout {
							stalled.Store(true)
							cancelAttempt()
							return
						}
					}
				}
			}()
		}

		callbackInterval := downloadCallbackInterval
		if downloadIdleTimeout > 0 && downloadIdleTimeout/3 < callbackInterval {
			callbackInterval = downloadIdleTimeout / 3
		}
		if callbackInterval < 15*time.Millisecond {
			callbackInterval = 15 * time.Millisecond
		}

		req, err := http.NewRequestWithContext(attemptCtx, http.MethodGet, downloadURL, nil)
		if err != nil {
			return err
		}
		resp, err := cli.Do(req)
		if err != nil {
			if stalled.Load() && ctx.Err() == nil {
				return fmt.Errorf("download stalled: no data received for %s: %w", downloadIdleTimeout, err)
			}
			return err
		}
		defer resp.Body.Close()

		if resp.StatusCode >= 500 {
			return fmt.Errorf("server error: %d", resp.StatusCode)
		}
		if resp.StatusCode >= 400 {
			return fmt.Errorf("download HTTP %d", resp.StatusCode)
		}

		outFile, err := os.Create(fileFullPath)
		if err != nil {
			return err
		}

		reportProgress := func(downloaded int64, force bool) {
			if downloaded > lastSeen.Load() {
				lastSeen.Store(downloaded)
				lastActivity.Store(time.Now().UnixNano())
			}
			if !showProgress && onProgress == nil {
				return
			}
			now := time.Now()
			if !force && !lastReport.IsZero() && now.Sub(lastReport) < callbackInterval {
				return
			}
			lastReport = now

			mu.Lock()
			defer mu.Unlock()

			if showProgress {
				if bar == nil {
					max := resp.ContentLength
					if max <= 0 {
						max = -1
					}
					bar = progressbar.NewOptions64(
						max,
						progressbar.OptionSetWriter(os.Stderr),
						progressbar.OptionShowBytes(true),
						progressbar.OptionSetWidth(24),
						progressbar.OptionSetDescription("Downloading..."),
						progressbar.OptionThrottle(200*time.Millisecond),
						progressbar.OptionClearOnFinish(),
					)
				}

				delta := downloaded - lastBytes
				if delta > 0 {
					_ = bar.Add64(delta)
					lastBytes = downloaded
				}
			}
			if onProgress != nil {
				onProgress(downloaded, resp.ContentLength)
			}
		}

		const maxExpectedSizeBytes = 1024 * 1024 * 1024 // 1 GiB
		buf := make([]byte, 32*1024)
		var downloaded int64
		var copyErr error
		for {
			nr, readErr := resp.Body.Read(buf)
			if nr > 0 {
				nw, writeErr := outFile.Write(buf[:nr])
				if nw > 0 {
					downloaded += int64(nw)
					reportProgress(downloaded, false)
				}
				if writeErr != nil {
					copyErr = writeErr
					break
				}
				if nr != nw {
					copyErr = io.ErrShortWrite
					break
				}
				if downloaded > maxExpectedSizeBytes {
					copyErr = fmt.Errorf("downloaded file too large (%d bytes > %d bytes), refusing to proceed; please check DownloadURL/GithubProxy",
						downloaded, int64(maxExpectedSizeBytes))
					break
				}
			}
			if readErr != nil {
				if readErr != io.EOF {
					copyErr = readErr
				}
				break
			}
		}

		if bar != nil {
			_ = bar.Finish()
			_, _ = fmt.Fprintln(os.Stderr)
		}

		closeErr := outFile.Close()
		if copyErr != nil {
			if stalled.Load() && ctx.Err() == nil {
				return fmt.Errorf("download stalled: no data received for %s: %w", downloadIdleTimeout, copyErr)
			}
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}

		if st, statErr := os.Stat(fileFullPath); statErr == nil {
			if st.Size() > maxExpectedSizeBytes {
				return fmt.Errorf("downloaded file too large (%d bytes > %d bytes), refusing to proceed; please check DownloadURL/GithubProxy",
					st.Size(), int64(maxExpectedSizeBytes))
			}
			if onProgress != nil {
				onProgress(st.Size(), st.Size())
			}
		}
		return nil
	}

	if err := failsafe.With(retryPolicy).Run(runAttempt); err != nil {
		logger.Logger(ctx).WithError(err).Error("download file from url error")
		return "", err
	}
	return fileFullPath, nil
}

func isRetryableDownloadErr(err error) bool {
	if err == nil {
		return false
	}
	// 网络抖动类：EOF/意外断开
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		return true
	}
	// 常见网络错误（net.Error）
	if ne, ok := err.(net.Error); ok {
		if ne.Timeout() || ne.Temporary() {
			return true
		}
	}
	// 不能用 errors.As（这里为了不引入更多依赖）：
	// 退而求其次：字符串匹配（兼容 req / tls / http2 的 wrapped error）
	msg := err.Error()
	switch {
	case msg == "unexpected EOF":
		return true
	case containsAny(msg,
		"connection reset by peer",
		"use of closed network connection",
		"TLS handshake timeout",
		"i/o timeout",
		"timeout",
		"temporary failure",
		"server error:",
		"download stalled",
		"http2:",
		"stream error",
	):
		return true
	default:
		return false
	}
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if len(sub) == 0 {
			continue
		}
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// generateRandomFileName 生成一个随机文件名
func generateRandomFileName(prefix, extension string) string {
	randomStr := randomString(8)
	fileName := fmt.Sprintf("%s_%s%s", prefix, randomStr, extension)
	return fileName
}

// randomString 生成一个指定长度的随机字符串
func randomString(length int) string {
	charset := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	bytes := make([]byte, length)
	for i := range bytes {
		bytes[i] = charset[rand.Intn(len(charset))]
	}

	return string(bytes)
}

// ExtractGZTo decompresses the srcGZ file into a temporary directory,
// renames the extracted file to newName, moves it to destDir, and sets executable permissions (0755).
// It returns the full path of the final file on success.
func ExtractGZTo(srcGZ, newName, destDir string) (string, error) {
	// 1. Open source .gz file
	f, err := os.Open(srcGZ)
	if err != nil {
		return "", fmt.Errorf("failed to open source gzip file %q: %w", srcGZ, err)
	}
	defer f.Close()

	// 2. Create gzip reader
	zr, err := gzip.NewReader(f)
	if err != nil {
		return "", fmt.Errorf("failed to create gzip reader for %q: %w", srcGZ, err)
	}
	defer zr.Close()

	// Stage on the destination filesystem so rename stays atomic across mounts.
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create destination directory %q: %w", destDir, err)
	}
	tmpDir, err := os.MkdirTemp(destDir, ".workerd-extract-*")
	if err != nil {
		return "", fmt.Errorf("failed to create temporary directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	// 4. Create the output file in the temp directory with the new name
	tmpFilePath := filepath.Join(tmpDir, newName)
	outFile, err := os.Create(tmpFilePath)
	if err != nil {
		return "", fmt.Errorf("failed to create temp file %q: %w", tmpFilePath, err)
	}
	defer outFile.Close()

	// 5. Decompress into temp file
	if _, err := io.Copy(outFile, zr); err != nil {
		return "", fmt.Errorf("failed to write decompressed data to %q: %w", tmpFilePath, err)
	}

	if err := outFile.Chmod(0755); err != nil {
		return "", fmt.Errorf("failed to set executable permission: %w", err)
	}
	if err := outFile.Close(); err != nil {
		return "", err
	}

	// 7. Move the file to the destination directory
	finalPath := filepath.Join(destDir, newName)
	if err := os.Rename(tmpFilePath, finalPath); err != nil {
		return "", fmt.Errorf("failed to move file to %q: %w", finalPath, err)
	}

	return finalPath, nil
}
