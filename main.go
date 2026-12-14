package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// tokens read from tokens.json
type Tokens struct {
	RefreshToken string `json:"refresh_token"`
	ClientID		 string `json:"client_ID"`
	ClientSecret string `json:"client_secret"`
}

// access token value with its ttl
type AccessToken struct {
	Value	string `json:"access_token"`
	Ttl		int 	 `json:"expires_in"`
}

// refreshes the access token
func refreshAccessToken(refreshToken, clientID, clientSecret string) (*AccessToken, error){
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
		return nil, err
	}

	req.SetBasicAuth(clientID, clientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	// send the http request
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	// read in the response
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	// handle error codes
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Token request failed (%d): %s", resp.StatusCode, string(body))
	}

	// set the access token from the response
	var accessToken AccessToken
	err = json.Unmarshal(body, &accessToken)
	if err != nil {
		return nil, err
	}

	fmt.Println("Done")
	return &accessToken, nil
}

func main(){
	// read in the data from tokens.json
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

	// refresh access token, store in memory
	accessToken, err := refreshAccessToken(tokens.RefreshToken, tokens.ClientID, tokens.ClientSecret)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(accessToken.Value)
	fmt.Println(accessToken.Ttl)
}
