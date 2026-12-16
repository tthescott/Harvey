package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// tokens read from tokens.json
type Tokens struct {
	RefreshToken string `json:"refresh_token"`
	ClientID     string `json:"client_ID"`
	ClientSecret string `json:"client_secret"`
}

// data needed from the access token refresh response
type AccessTokenResponse struct {
	Value	string `json:"access_token"`
	Ttl		int 	 `json:"expires_in"`
}

// data needed from the get playback state response
type PlaybackStateResponse struct {
	Type				 string `json:"currently_playing_type"`
	Item				 Item   `json:"item"`
	ShuffleState bool   `json:"shuffle_state"`
}
type Item struct {
	ID string `json:"id"`
}

// refreshes the access token and calculates and sets refreshOclock
func refreshAccessToken(refreshToken, clientID, clientSecret string, refreshOclock *int) (string, error){
	fmt.Print("Refreshing access token ... ")

	// build out the http request
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)

	req, err := http.NewRequest(
		http.MethodPost,
		"https://accounts.spotify.com/api/token",
		strings.NewReader(form.Encode()),
	)
	if err != nil {
		return "", err
	}

	req.SetBasicAuth(clientID, clientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	// send request, receive and read response, handle error codes
	var body []byte
	retry := true
	for retry {
		// send http request
		client := &http.Client{Timeout: 15 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
	
		// read in response
		body, err = io.ReadAll(resp.Body)
		if err != nil {
			return "", err
		}
	
		// handle error codes
		switch resp.StatusCode {
		case http.StatusOK:
			retry = false
		case http.StatusTooManyRequests:
			// wait then try again
			sleepyTime, err := strconv.Atoi(resp.Header.Get("Retry-After"))
			if err != nil {
				return "", err
			}
			fmt.Printf("Too many requests, waiting for %d seconds ... ", sleepyTime)
			time.Sleep(time.Duration(sleepyTime) * time.Second)
		default:
			return "", fmt.Errorf("Token request failed (%d): %s", resp.StatusCode, string(body))
		}
	}

	// set the access token from the response
	var accessTokenResponse AccessTokenResponse
	err = json.Unmarshal(body, &accessTokenResponse)
	if err != nil {
		return "", err
	}
	accessToken := accessTokenResponse.Value

	// calculate and set refreshOclock to 10 mins before the expiry time
	*refreshOclock = int(time.Now().Unix()) + accessTokenResponse.Ttl - 720

	fmt.Println("Done")
	return accessToken, nil
}

// gets the playback state
func getPlaybackState(accessToken string) (*PlaybackStateResponse, bool, error){
	fmt.Print("Getting playback state ... ")

	// build out http request
	req, err := http.NewRequest(
		http.MethodGet,
		"https://api.spotify.com/v1/me/player",
		nil,
	)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Authorization", "Bearer " + accessToken)

	// send request, receive and read response, handle error codes
	var body []byte
	retry := true
	for retry {
		// send http request
		client := &http.Client{Timeout: 15 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			return nil, false, err
		}
		defer resp.Body.Close()
	
		// read in response
		body, err = io.ReadAll(resp.Body)
		if err != nil {
			return nil, false, err
		}
	
		// handle error codes
		switch resp.StatusCode {
		case http.StatusOK:
			retry = false
		case http.StatusTooManyRequests:
			// wait then try again
			sleepyTime, err := strconv.Atoi(resp.Header.Get("Retry-After"))
			if err != nil {
				return nil, false, err
			}
			fmt.Printf("Too many requests, waiting for %d seconds ... ", sleepyTime)
			time.Sleep(time.Duration(sleepyTime) * time.Second)
		case http.StatusNoContent:
			// no active session -> empty response
			return nil, false, nil
		// TODO: handle expired access token
		default:
			return nil, false, fmt.Errorf("Token request failed (%d): %s", resp.StatusCode, string(body))
		}
	}

	// set the playback state from the response
	var playbackState PlaybackStateResponse
	err = json.Unmarshal(body, &playbackState)
	if err != nil {
		return nil, false, err
	}

	fmt.Println("Done")
	return &playbackState, true, nil
}

func main(){

	// the access token
	var accessToken string

	// the time (in seconds) the access token needs to be refreshed after
	refreshOclock := int(time.Now().Unix())

	// read in the tokens from tokens.json
	fmt.Print("Reading tokens from json ... ")
	jsonData, err := os.ReadFile("tokens.json")
	if err != nil {
		log.Fatal(err)
	}

	// set the refresh token, clientID, and clientSecret
	var tokens Tokens
	err = json.Unmarshal(jsonData, &tokens)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Done")

	// main logic loop
	for true {

		// check if access token is expired
		// always runs on startup
		if int(time.Now().Unix()) >= refreshOclock {
			// refresh access token, store in memory
			accessToken, err = refreshAccessToken(tokens.RefreshToken, tokens.ClientID, tokens.ClientSecret, &refreshOclock)
			if err != nil {
				log.Fatal(err)
			}
		}

		// get the playback state
		playbackState, isActive, err := getPlaybackState(accessToken)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(playbackState)
		fmt.Println(isActive)

		// queue a song?
		if isActive && playbackState.Type == "track" {
			time.Sleep(5 * time.Second)
		} else {
			time.Sleep(5 * time.Minute)
		}
	}
}
