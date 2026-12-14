package main

import (
	// "fmt"
	"encoding/json"
	"log"
	"net/url"
	"os"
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
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)

	return &accessToken, nil
}

func main(){
	// read in the data from tokens.json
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

	// refresh access token, store in memory
	accessToken, err := refreshAccessToken(tokens.RefreshToken, tokens.ClientID, tokens.ClientSecret)
	if err != nil {
		log.Fatal(err)
	}
}
