package main

import (
	"flag"
	"fmt"
	"os"
)

// Config holds the configuration for the Wayback Machine Downloader
type Config struct {
	BaseURL       string
	ExactURL      bool
	Directory     string
	AllTimestamps bool
	FromTimestamp int
	ToTimestamp   int
	OnlyFilter    string
	ExcludeFilter string
	All           bool
	MaximumPages  int
	ThreadsCount  int
	ListOnly      bool
}

func main() {
	config := Config{}

	flag.StringVar(&config.BaseURL, "url", "", "The base URL to download from Wayback Machine")
	flag.BoolVar(&config.ExactURL, "exact-url", false, "Download only the exact URL")
	flag.StringVar(&config.Directory, "dir", "", "Directory to save the downloaded files")
	flag.BoolVar(&config.AllTimestamps, "all-timestamps", false, "Download all available timestamps for each file")
	flag.IntVar(&config.FromTimestamp, "from", 0, "Download snapshots from this timestamp (e.g., 20060102150405)")
	flag.IntVar(&config.ToTimestamp, "to", 0, "Download snapshots to this timestamp (e.g., 20060102150405)")
	flag.StringVar(&config.OnlyFilter, "only", "", "Only download URLs matching this regex filter")
	flag.StringVar(&config.ExcludeFilter, "exclude", "", "Exclude URLs matching this regex filter")
	flag.BoolVar(&config.All, "all", false, "Download all files, even if they return an error")
	flag.IntVar(&config.MaximumPages, "max-pages", 100, "Maximum number of snapshot pages to retrieve from Wayback Machine API")
	flag.IntVar(&config.ThreadsCount, "threads", 1, "Number of concurrent download threads")
	flag.BoolVar(&config.ListOnly, "list", false, "Only list file URLs in JSON format, won't download anything")

	flag.Parse()

	if config.BaseURL == "" {
		fmt.Println("Error: --url is required")
		flag.Usage()
		os.Exit(1)
	}

	downloader := NewDownloader(config)

	var err error
	if config.ListOnly {
		err = downloader.ListFiles()
	} else {
		err = downloader.DownloadFiles()
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "Error during operation: %v\n", err)
		os.Exit(1)
	}
}
