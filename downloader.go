package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Downloader holds the state and configuration for the download process.
type Downloader struct {
	Config
	fileListByTimestamp []FileRemoteInfo
	fileQueue           chan FileRemoteInfo
	processedFileCount  int
	semaphore           *sync.Mutex
}

// FileRemoteInfo represents information about a file to be downloaded.
type FileRemoteInfo struct {
	FileURL   string `json:"file_url"`
	Timestamp string `json:"timestamp"`
	FileID    string `json:"file_id"`
}

// NewDownloader creates a new Downloader instance.
func NewDownloader(config Config) *Downloader {
	return &Downloader{
		Config:    config,
		semaphore: &sync.Mutex{},
	}
}

// backupName extracts the backup name from the base URL.
func (d *Downloader) backupName() string {
	parsedURL, err := url.Parse(d.BaseURL)
	if err != nil || parsedURL.Host == "" {
		return d.BaseURL // Fallback if URL parsing fails
	}
	return parsedURL.Host
}

// backupPath determines the local directory path for saving files.
func (d *Downloader) backupPath() string {
	if d.Directory != "" {
		return filepath.Clean(d.Directory) + string(os.PathSeparator)
	}
	return filepath.Join("websites", d.backupName()) + string(os.PathSeparator)
}

// matchOnlyFilter checks if a file URL matches the only_filter regex.
func (d *Downloader) matchOnlyFilter(fileURL string) bool {
	if d.OnlyFilter == "" {
		return true
	}

	// Assuming ToRegex function exists and returns a *regexp.Regexp or error
	regex, err := ToRegex(d.OnlyFilter)
	if err != nil {
		// Fallback to simple string inclusion if regex is invalid
		return strings.Contains(strings.ToLower(fileURL), strings.ToLower(d.OnlyFilter))
	}
	return regex.MatchString(fileURL)
}

// matchExcludeFilter checks if a file URL matches the exclude_filter regex.
func (d *Downloader) matchExcludeFilter(fileURL string) bool {
	if d.ExcludeFilter == "" {
		return false
	}

	// Assuming ToRegex function exists and returns a *regexp.Regexp or error
	regex, err := ToRegex(d.ExcludeFilter)
	if err != nil {
		// Fallback to simple string inclusion if regex is invalid
		return strings.Contains(strings.ToLower(fileURL), strings.ToLower(d.ExcludeFilter))
	}
	return regex.MatchString(fileURL)
}

// getFilesToConsider fetches all snapshots from the Wayback Machine API.
func (d *Downloader) getFilesToConsider() ([]FileRemoteInfo, error) {
	fmt.Print("Getting snapshot pages")
	var allSnapshots []FileRemoteInfo

	snapshots, err := d.getRawListFromAPI(d.BaseURL, -1) // -1 for no page index initially
	if err != nil {
		return nil, err
	}
	allSnapshots = append(allSnapshots, snapshots...)
	fmt.Print(".")

	if !d.ExactURL {
		for pageIndex := 0; pageIndex < d.MaximumPages; pageIndex++ {
			snapshots, err := d.getRawListFromAPI(d.BaseURL+"/*", pageIndex)
			if err != nil {
				return nil, err
			}
			if len(snapshots) == 0 {
				break
			}
			allSnapshots = append(allSnapshots, snapshots...)
			fmt.Print(".")
		}
	}
	fmt.Printf(" found %d snapshots to consider.\n", len(allSnapshots))
	fmt.Println()

	return allSnapshots, nil
}

// getFileListCurated processes the raw snapshot list and applies filters.
func (d *Downloader) getFileListCurated(allSnapshots []FileRemoteInfo) map[string]FileRemoteInfo {
	fileListCurated := make(map[string]FileRemoteInfo)

	for _, snapshot := range allSnapshots {
		if !strings.Contains(snapshot.FileURL, "/") {
			continue
		}

		parts := strings.Split(snapshot.FileURL, "/")
		fileID := strings.Join(parts[3:], "/")
		fileID, _ = url.QueryUnescape(fileID)
		fileID = TidyBytes(fileID) // Assuming TidyBytes function exists

		if d.matchExcludeFilter(snapshot.FileURL) {
			fmt.Printf("File url matches exclude filter, ignoring: %s\n", snapshot.FileURL)
			continue
		}
		if !d.matchOnlyFilter(snapshot.FileURL) {
			fmt.Printf("File url doesn't match only filter, ignoring: %s\n", snapshot.FileURL)
			continue
		}

		if existing, ok := fileListCurated[fileID]; ok {
			if existing.Timestamp < snapshot.Timestamp {
				fileListCurated[fileID] = snapshot
			}
		} else {
			fileListCurated[fileID] = snapshot
		}
	}
	return fileListCurated
}

// getFileListAllTimestamps processes the raw snapshot list for all timestamps.
func (d *Downloader) getFileListAllTimestamps(allSnapshots []FileRemoteInfo) map[string]FileRemoteInfo {
	fileListCurated := make(map[string]FileRemoteInfo)

	for _, snapshot := range allSnapshots {
		if !strings.Contains(snapshot.FileURL, "/") {
			continue
		}

		parts := strings.Split(snapshot.FileURL, "/")
		fileID := strings.Join(parts[3:], "/")
		
		fileIDAndTimestamp := fmt.Sprintf("%s/%s", snapshot.Timestamp, fileID)
		fileIDAndTimestamp, _ = url.QueryUnescape(fileIDAndTimestamp)
		fileIDAndTimestamp = TidyBytes(fileIDAndTimestamp) // Assuming TidyBytes function exists

		if d.matchExcludeFilter(snapshot.FileURL) {
			fmt.Printf("File url matches exclude filter, ignoring: %s\n", snapshot.FileURL)
			continue
		}
		if !d.matchOnlyFilter(snapshot.FileURL) {
			fmt.Printf("File url doesn't match only filter, ignoring: %s\n", snapshot.FileURL)
			continue
		}

		if _, ok := fileListCurated[fileIDAndTimestamp]; ok {
			// fmt.Printf("Duplicate file and timestamp combo, ignoring: %s\n", fileID) // verbose only
		} else {
			fileListCurated[fileIDAndTimestamp] = snapshot
		}
	}
	fmt.Printf("file_list_curated: %d\n", len(fileListCurated))
	return fileListCurated
}

// getFileListByTimestamp retrieves the curated list of files to download.
func (d *Downloader) getFileListByTimestamp() ([]FileRemoteInfo, error) {
	allSnapshots, err := d.getFilesToConsider()
	if err != nil {
		return nil, err
	}

	var curatedMap map[string]FileRemoteInfo
	if d.AllTimestamps {
		curatedMap = d.getFileListAllTimestamps(allSnapshots)
	} else {
		curatedMap = d.getFileListCurated(allSnapshots)
	}

	var files []FileRemoteInfo
	for fileID, info := range curatedMap {
		info.FileID = fileID
		files = append(files, info)
	}

	// Sort by timestamp in descending order if not all timestamps
	if !d.AllTimestamps {
		// This sorting logic needs to be implemented if necessary, Ruby's sort_by is more complex
		// For now, we'll just return the map converted to a slice
	}

	return files, nil
}

// ListFiles retrieves and prints the list of files to be downloaded in JSON format.
func (d *Downloader) ListFiles() error {
	files, err := d.getFileListByTimestamp()
	if err != nil {
		return err
	}

	fmt.Println("[")
	for i, file := range files {
		jsonOutput, err := json.Marshal(file) // Assuming json package is imported
		if err != nil {
			return err
		}
		fmt.Print(string(jsonOutput))
		if i < len(files)-1 {
			fmt.Println(",")
		} else {
			fmt.Println()
		}
	}
	fmt.Println("]")

	return nil
}

// DownloadFiles initiates the multi-threaded download process.
func (d *Downloader) DownloadFiles() error {
	startTime := time.Now()
	fmt.Printf("Downloading %s to %s from Wayback Machine archives.\n", d.BaseURL, d.backupPath())
	fmt.Println()

	files, err := d.getFileListByTimestamp()
	if err != nil {
		return err
	}
	d.fileListByTimestamp = files

	if len(d.fileListByTimestamp) == 0 {
		fmt.Println("No files to download.")
		if d.FromTimestamp != 0 {
			fmt.Printf("\t* From timestamp too much in the future. (%d)\n", d.FromTimestamp)
		}
		if d.ToTimestamp != 0 {
			fmt.Printf("\t* To timestamp too much in the past. (%d)\n", d.ToTimestamp)
		}
		if d.OnlyFilter != "" {
			fmt.Printf("\t* Only filter too restrictive (%s)\n", d.OnlyFilter)
		}
		if d.ExcludeFilter != "" {
			fmt.Printf("\t* Exclude filter too wide (%s)\n", d.ExcludeFilter)
		}
		return nil
	}

	fmt.Printf("%d files to download:\n", len(d.fileListByTimestamp))

	d.fileQueue = make(chan FileRemoteInfo, len(d.fileListByTimestamp))
	for _, file := range d.fileListByTimestamp {
		d.fileQueue <- file
	}
	close(d.fileQueue)

	var wg sync.WaitGroup
	numThreads := d.ThreadsCount
	if numThreads == 0 {
		numThreads = 1
	}

	for i := 0; i < numThreads; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for fileRemoteInfo := range d.fileQueue {
				d.downloadFile(fileRemoteInfo)
			}
		}()
	}

	wg.Wait()

	endTime := time.Now()
	fmt.Println()
	fmt.Printf("Download completed in %.2fs, saved in %s (%d files)\n", endTime.Sub(startTime).Seconds(), d.backupPath(), len(d.fileListByTimestamp))

	return nil
}

// downloadFile handles the download of a single file.
func (d *Downloader) downloadFile(fileRemoteInfo FileRemoteInfo) {
	fileURL := fileRemoteInfo.FileURL
	fileID := fileRemoteInfo.FileID
	fileTimestamp := fileRemoteInfo.Timestamp

	dirPath := d.backupPath()
	filePath := dirPath

	// Determine file path based on whether it's a directory or a file
	fileParts := strings.Split(fileID, "/")
	if fileID == "" {
		filePath = filepath.Join(dirPath, "index.html")
	} else if strings.HasSuffix(fileURL, "/") || !strings.Contains(fileParts[len(fileParts)-1], ".") {
		dirPath = filepath.Join(dirPath, fileID)
		filePath = filepath.Join(dirPath, "index.html")
	} else {
		dirPath = filepath.Join(dirPath, strings.Join(fileParts[0:len(fileParts)-1], string(os.PathSeparator)))
		filePath = filepath.Join(dirPath, fileParts[len(fileParts)-1])
	}

	// Windows path sanitization (Ruby's Gem.win_platform? equivalent)
	// In Go, we generally rely on filepath.Join and os.MkdirAll to handle platform specifics.
	// If specific character replacement is needed, it would go here.

	if _, err := os.Stat(filePath); err == nil {
		d.semaphore.Lock()
		d.processedFileCount++
		fmt.Printf("%s # %s already exists. (%d/%d)\n", fileURL, filePath, d.processedFileCount, len(d.fileListByTimestamp))
		d.semaphore.Unlock()
		return
	}

	err := os.MkdirAll(dirPath, os.ModePerm)
	if err != nil {
		fmt.Printf("Error creating directory %s: %v\n", dirPath, err)
		return
	}

	outFile, err := os.Create(filePath)
	if err != nil {
		fmt.Printf("Error creating file %s: %v\n", filePath, err)
		return
	}
	defer outFile.Close()

	// Construct Wayback Machine URL for the snapshot
	waybackURL := fmt.Sprintf("https://web.archive.org/web/%sid_/%s", fileTimestamp, fileURL)

	resp, err := http.Get(waybackURL)
	if err != nil {
		fmt.Printf("%s # %v\n", fileURL, err)
		if d.All {
			// In Ruby, it writes e.io.read even on error. For Go, we might just log the error
			// and continue, or write a placeholder/empty file if d.All is true.
			fmt.Printf("%s saved anyway (error occurred).\n", filePath)
		}
		return
	}
	defer resp.Body.Close()

	_, err = io.Copy(outFile, resp.Body)
	if err != nil {
		fmt.Printf("%s # Error writing to file %s: %v\n", fileURL, filePath, err)
		return
	}

	d.semaphore.Lock()
	d.processedFileCount++
	fmt.Printf("%s -> %s (%d/%d)\n", fileURL, filePath, d.processedFileCount, len(d.fileListByTimestamp))
	d.semaphore.Unlock()

	// Ruby's ensure block for deleting empty files
	fileInfo, err := outFile.Stat()
	if err == nil && fileInfo.Size() == 0 && !d.All {
		os.Remove(filePath)
		fmt.Printf("%s was empty and was removed.\n", filePath)
	}
}
