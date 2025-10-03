package main

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"net/url"
	"strconv"
)

// getRawListFromAPI fetches a raw list of snapshots from the Wayback Machine CDX API.
func (d *Downloader) getRawListFromAPI(targetURL string, pageIndex int) ([]FileRemoteInfo, error) {
	requestURL, err := url.Parse("https://web.archive.org/cdx/search/xd")
	if err != nil {
		return nil, fmt.Errorf("error parsing base URL: %w", err)
	}

	params := url.Values{}
	params.Add("output", "json")
	params.Add("url", targetURL)

	// Add parameters for API
	params.Add("fl", "timestamp,original")
	params.Add("collapse", "digest")
	params.Add("gzip", "false")

	if !d.All {
		params.Add("filter", "statuscode:200")
	}

	if d.FromTimestamp != 0 {
		params.Add("from", strconv.Itoa(d.FromTimestamp))
	}
	if d.ToTimestamp != 0 {
		params.Add("to", strconv.Itoa(d.ToTimestamp))
	}

	if pageIndex != -1 {
		params.Add("page", strconv.Itoa(pageIndex))
	}

	requestURL.RawQuery = params.Encode()

	resp, err := http.Get(requestURL.String())
	if err != nil {
		return nil, fmt.Errorf("error making API request: %w", err)
	}
	defer resp.Body.Close()

	body, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("error reading API response: %w", err)
	}

	var rawJSON [][]string
	err = json.Unmarshal(body, &rawJSON)
	if err != nil {
		// If parsing fails, it might be an empty array or malformed JSON
		return []FileRemoteInfo{}, nil
	}

	if len(rawJSON) > 0 && len(rawJSON[0]) == 2 && rawJSON[0][0] == "timestamp" && rawJSON[0][1] == "original" {
		rawJSON = rawJSON[1:] // Remove header row
	}

	var snapshots []FileRemoteInfo
	for _, item := range rawJSON {
		if len(item) == 2 {
			snapshots = append(snapshots, FileRemoteInfo{
				Timestamp: item[0],
				FileURL:   item[1],
			})
		}
	}

	return snapshots, nil
}
