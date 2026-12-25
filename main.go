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


// time to wait when Spotify is actively playing a track
const ACTIVE_WAIT_TIME = 30 * time.Second

// time to wait when Spotify is not actively playing a track
const IDLE_WAIT_TIME = 2 * time.Minute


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
	Type			string `json:"currently_playing_type"`
	Item			Item   `json:"item"`
	ShuffleOn bool   `json:"shuffle_state"`
}
type Item struct {
	ID string `json:"id"`
}


// backoff waits the amount of seconds designated by the Retry-After header in a 429 response
func backoff(resp *http.Response){
	sleepyTime, err := strconv.Atoi(resp.Header.Get("Retry-After"))
	if err != nil {
		sleepyTime = 300
	}
	fmt.Printf("Too many requests, waiting for %d seconds ... ", sleepyTime)
	log.Println(fmt.Errorf("Too many requests, waiting for %d seconds", sleepyTime))
	time.Sleep(time.Duration(sleepyTime) * time.Second)
}

// refreshAccessToken refreshes the access token and calculates and sets refreshOclock
//
// returns the access token if no errors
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

	// send request, receive and read response, handle response codes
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
	
		// handle response codes
		switch resp.StatusCode {
		case http.StatusOK:
			retry = false
		case http.StatusTooManyRequests:
			backoff(resp)
		case http.StatusUnauthorized:
			return "", fmt.Errorf("Refresh token expired")
		default:
			fmt.Printf("Code %d: %s\n", resp.StatusCode, string(body))
			log.Println(fmt.Errorf("Code %d: %s\n", resp.StatusCode, string(body)))
			fmt.Print("Waiting for a minute ... ")
			time.Sleep(time.Minute)
			fmt.Println("Done")
		}
	}

	// set the access token from the response
	var accessTokenResponse AccessTokenResponse
	err = json.Unmarshal(body, &accessTokenResponse)
	if err != nil {
		return "", err
	}

	// calculate and set refreshOclock to 10 mins before the expiry time
	*refreshOclock = int(time.Now().Unix()) + accessTokenResponse.Ttl - 720

	fmt.Println("Done")
	return accessTokenResponse.Value, nil
}

// getPlaybackState gets the playback state from Spotify
// 
// prints "Active" if a track is being played, else "Idle"
// 
// returns the playback state if there is an active session, else nil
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

	// send request, receive and read response, handle response codes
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
	
		// handle response codes
		switch resp.StatusCode {
		case http.StatusOK:
			retry = false
		case http.StatusTooManyRequests:
			backoff(resp)
		case http.StatusNoContent:
			// 204 = empty PlaybackStateResponse -> no active session
			fmt.Println("Idle")
			return nil, false, nil
		case http.StatusUnauthorized:
			// 401 = expired access token -> skip to refresh access token in main loop
			fmt.Println("Access token expired")
			return nil, false, nil
		default:
			fmt.Printf("Code %d: %s\n", resp.StatusCode, string(body))
			log.Println(fmt.Errorf("Code %d: %s\n", resp.StatusCode, string(body)))
			fmt.Print("Waiting for a minute ... ")
			time.Sleep(time.Minute)
			fmt.Println("Done")
		}
	}

	// set the playback state from the response
	var playbackState PlaybackStateResponse
	err = json.Unmarshal(body, &playbackState)
	if err != nil {
		return nil, false, err
	}

	if playbackState.Type == "track" {
		fmt.Println("Active")
		return &playbackState, true, nil
	} else {
		fmt.Println("Idle")
		return &playbackState, false, nil
	}
}

// queue queues the specified track
func queue(linkedID, accessToken string) (error){
	fmt.Print("Adding track to queue ... ")

	// build out the http request
	req, err := http.NewRequest(
		http.MethodPost,
		"https://api.spotify.com/v1/me/player/queue?uri=spotify%3Atrack%3A" + linkedID,
		nil,
	)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer " + accessToken)

	// send request, handle response codes
	for true {
		// send http request
		client := &http.Client{Timeout: 15 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
	
		// handle response codes
		switch resp.StatusCode {
		case http.StatusOK, http.StatusNoContent:
			fmt.Println("Done")
			return nil
		case http.StatusTooManyRequests:
			backoff(resp)
		case http.StatusUnauthorized:
			// 401 = expired access token -> skip to refresh access token in main loop
			fmt.Println("Access token expired")
			return nil
		default:
			fmt.Printf("Code %d\n", resp.StatusCode)
			log.Println(fmt.Errorf("Code %d\n", resp.StatusCode))
			fmt.Print("Waiting for a minute ... ")
			time.Sleep(time.Minute)
			fmt.Println("Done")
		}
	}
	return nil
}

// writeError writes an error to error.log and console
func writeError(err error){
	log.Println(err)
	fmt.Println(err)
}


func main(){

	var accessToken string
	var lastPlayed string
	var tokens Tokens
	var links map[string]string

	// the time (in seconds) the access token needs to be refreshed after
	refreshOclock := int(time.Now().Unix())

	// set up error logging
	f, err := os.OpenFile("error.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	log.SetOutput(f)

	// read in tokens from json
	fmt.Print("Reading tokens ... ")
	jsonData, err := os.ReadFile("tokens.json")
	if err != nil {
		writeError(err)
		return
	}
	if json.Unmarshal(jsonData, &tokens) != nil {
		writeError(err)
		return
	}
	fmt.Println("Done")

	// read in track links from json
	fmt.Print("Reading track links ... ")
	jsonData, err = os.ReadFile("links.json")
	if err != nil {
		writeError(err)
		return
	}
	if json.Unmarshal(jsonData, &links) != nil {
		writeError(err)
		return
	}
	fmt.Println("Done")

	// main logic loop
	for true {

		// check if access token is expired
		// always runs on startup
		if int(time.Now().Unix()) >= refreshOclock {
			// refresh and set access token
			accessToken, err = refreshAccessToken(tokens.RefreshToken, tokens.ClientID, tokens.ClientSecret, &refreshOclock)
			if err != nil {
				writeError(err)
			}
		}

		// get the playback state
		playbackState, isActive, err := getPlaybackState(accessToken)
		if err != nil {
			writeError(err)
		}

		// queue a track?
		if isActive {
			if linkedID, IDIsKey := links[playbackState.Item.ID]; IDIsKey && 
			playbackState.Item.ID != lastPlayed && 
			playbackState.ShuffleOn {
				err = queue(linkedID, accessToken)
				if err != nil {
					writeError(err)
				}
				lastPlayed = playbackState.Item.ID
			}
			time.Sleep(ACTIVE_WAIT_TIME)
		} else {
			time.Sleep(IDLE_WAIT_TIME)
		}
	}
}
