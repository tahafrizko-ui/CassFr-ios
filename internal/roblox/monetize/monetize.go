package monetize

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"

	"github.com/kartFr/Asset-Reuploader/internal/roblox"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrRateLimited   = errors.New("rate limited")
	ErrModerated     = errors.New("name or description was moderated")
	ErrNotAuthorized = errors.New("not authorized")
	ErrNoIcon        = errors.New("no icon available")
)

type Info struct {
	ID          int64
	Name        string
	Description string
	Price       int64
	HasPrice    bool
	IsForSale   bool
	IconAssetID int64
	CreatorType string
	CreatorID   int64
}

type infoBody struct {
	Name           string `json:"Name"`
	Description    string `json:"Description"`
	PriceInRobux   *int64 `json:"PriceInRobux"`
	IsForSale      bool   `json:"IsForSale"`
	IconImageAsset int64  `json:"IconImageAssetId"`
	Creator        struct {
		CreatorType     string `json:"CreatorType"`
		CreatorTargetID int64  `json:"CreatorTargetId"`
	} `json:"Creator"`
}

func errorMessage(body []byte, status string) string {
	var parsed struct {
		Message string `json:"message"`
		Errors  []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if json.Unmarshal(body, &parsed) == nil {
		if len(parsed.Errors) > 0 && parsed.Errors[0].Message != "" {
			return parsed.Errors[0].Message
		}
		if parsed.Message != "" {
			return parsed.Message
		}
	}
	return status
}

func classify(status int, body []byte, statusText string) error {
	message := errorMessage(body, statusText)
	lower := strings.ToLower(message)
	switch {
	case status == http.StatusTooManyRequests:
		return ErrRateLimited
	case status == http.StatusUnauthorized:
		return ErrNotAuthorized
	case strings.Contains(lower, "moderat") || strings.Contains(lower, "inappropriate"):
		return ErrModerated
	}
	return errors.New(message)
}

func send(c *roblox.Client, build func() (*http.Request, error)) (int, []byte, error) {
	for attempt := 0; attempt < 2; attempt++ {
		req, err := build()
		if err != nil {
			return 0, nil, err
		}
		req.AddCookie(&http.Cookie{Name: ".ROBLOSECURITY", Value: c.Cookie})
		req.Header.Set("x-csrf-token", c.GetToken())
		req.Header.Set("User-Agent", "RobloxStudio/WinInet")

		resp, err := c.DoRequest(req)
		if err != nil {
			return 0, nil, err
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		resp.Body.Close()
		if readErr != nil {
			return 0, nil, readErr
		}

		if resp.StatusCode == http.StatusForbidden {
			if token := resp.Header.Get("x-csrf-token"); token != "" && token != c.GetToken() {
				c.SetToken(token)
				continue
			}
		}
		return resp.StatusCode, body, nil
	}
	return 0, nil, errors.New("csrf token was rejected")
}

func fetchInfo(c *roblox.Client, endpoint string, id int64) (*Info, error) {
	status, body, err := send(c, func() (*http.Request, error) {
		return http.NewRequest("GET", endpoint, http.NoBody)
	})
	if err != nil {
		return nil, err
	}

	switch status {
	case http.StatusOK:
		var parsed infoBody
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, err
		}
		info := &Info{
			ID:          id,
			Name:        parsed.Name,
			Description: parsed.Description,
			IsForSale:   parsed.IsForSale,
			IconAssetID: parsed.IconImageAsset,
			CreatorType: parsed.Creator.CreatorType,
			CreatorID:   parsed.Creator.CreatorTargetID,
		}
		if parsed.PriceInRobux != nil {
			info.Price = *parsed.PriceInRobux
			info.HasPrice = true
		}
		return info, nil
	case http.StatusBadRequest, http.StatusNotFound:
		return nil, ErrNotFound
	}
	return nil, classify(status, body, strconv.Itoa(status))
}

func GamePassInfo(c *roblox.Client, id int64) (*Info, error) {
	return fetchInfo(c, fmt.Sprintf("https://apis.roblox.com/game-passes/v1/game-passes/%d/product-info", id), id)
}

func DevProductInfo(c *roblox.Client, id int64) (*Info, error) {
	return fetchInfo(c, fmt.Sprintf("https://economy.roblox.com/v2/developer-products/%d/info", id), id)
}

func fetchIcon(c *roblox.Client, endpoint string) ([]byte, error) {
	status, body, err := send(c, func() (*http.Request, error) {
		return http.NewRequest("GET", endpoint, http.NoBody)
	})
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, classify(status, body, strconv.Itoa(status))
	}

	var parsed struct {
		Data []struct {
			State    string `json:"state"`
			ImageURL string `json:"imageUrl"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	if len(parsed.Data) == 0 || parsed.Data[0].State != "Completed" || parsed.Data[0].ImageURL == "" {
		return nil, ErrNoIcon
	}

	imageStatus, image, err := send(c, func() (*http.Request, error) {
		return http.NewRequest("GET", parsed.Data[0].ImageURL, http.NoBody)
	})
	if err != nil {
		return nil, err
	}
	if imageStatus != http.StatusOK || len(image) == 0 {
		return nil, ErrNoIcon
	}
	return image, nil
}

func GamePassIcon(c *roblox.Client, id int64) ([]byte, error) {
	return fetchIcon(c, fmt.Sprintf("https://thumbnails.roblox.com/v1/game-passes?gamePassIds=%d&size=150x150&format=Png&isCircular=false", id))
}

func DevProductIcon(c *roblox.Client, id int64) ([]byte, error) {
	return fetchIcon(c, fmt.Sprintf("https://thumbnails.roblox.com/v1/developer-products/icons?developerProductIds=%d&size=150x150&format=Png&isCircular=false", id))
}

func newForm(fields map[string]string, fileField string, file []byte) (*bytes.Buffer, string, error) {
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			return nil, "", err
		}
	}
	if len(file) > 0 {
		header := make(textproto.MIMEHeader)
		header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="icon.png"`, fileField))
		header.Set("Content-Type", "image/png")
		part, err := writer.CreatePart(header)
		if err != nil {
			return nil, "", err
		}
		if _, err := part.Write(file); err != nil {
			return nil, "", err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}
	return &buffer, writer.FormDataContentType(), nil
}

func postForm(c *roblox.Client, endpoint string, fields map[string]string, fileField string, file []byte) ([]byte, error) {
	status, body, err := send(c, func() (*http.Request, error) {
		form, contentType, err := newForm(fields, fileField, file)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequest("POST", endpoint, form)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", contentType)
		return req, nil
	})
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, classify(status, body, strconv.Itoa(status))
	}
	return body, nil
}

func findID(body []byte, keys ...string) (int64, error) {
	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		return 0, err
	}
	for _, key := range keys {
		switch value := parsed[key].(type) {
		case float64:
			if value > 0 {
				return int64(value), nil
			}
		case string:
			if id, err := strconv.ParseInt(value, 10, 64); err == nil && id > 0 {
				return id, nil
			}
		}
	}
	return 0, errors.New("response had no id: " + string(body))
}

func CreateGamePass(c *roblox.Client, universeID int64, name, description string, icon []byte) (int64, error) {
	body, err := postForm(c, "https://apis.roblox.com/game-passes/v1/game-passes", map[string]string{
		"Name":        name,
		"Description": description,
		"UniverseId":  strconv.FormatInt(universeID, 10),
	}, "File", icon)
	if err != nil {
		return 0, err
	}
	return findID(body, "gamePassId", "GamePassId", "id", "Id", "targetId", "TargetId")
}

func SetGamePassPrice(c *roblox.Client, id int64, price int64, forSale bool) error {
	fields := map[string]string{"IsForSale": strconv.FormatBool(forSale)}
	if forSale {
		fields["Price"] = strconv.FormatInt(price, 10)
	}
	_, err := postForm(c, fmt.Sprintf("https://apis.roblox.com/game-passes/v1/game-passes/%d/details", id), fields, "", nil)
	return err
}

func CreateDevProduct(c *roblox.Client, universeID int64, name, description string, price int64) (int64, error) {
	query := url.Values{}
	query.Set("name", name)
	query.Set("description", description)
	query.Set("priceInRobux", strconv.FormatInt(price, 10))
	endpoint := fmt.Sprintf("https://apis.roblox.com/developer-products/v1/universes/%d/developerproducts?%s", universeID, query.Encode())

	status, body, err := send(c, func() (*http.Request, error) {
		return http.NewRequest("POST", endpoint, http.NoBody)
	})
	if err != nil {
		return 0, err
	}
	if status != http.StatusOK {
		return 0, classify(status, body, strconv.Itoa(status))
	}
	return findID(body, "id", "Id", "productId", "ProductId")
}

func SetDevProductIcon(c *roblox.Client, universeID, productID int64, icon []byte) error {
	_, err := postForm(c, fmt.Sprintf("https://apis.roblox.com/developer-products/v1/universes/%d/developerproducts/%d/image", universeID, productID), nil, "imageFile", icon)
	return err
}

func UniverseGamePassIDs(c *roblox.Client, universeID int64) (map[int64]struct{}, error) {
	ids := make(map[int64]struct{})
	cursor := ""
	for page := 0; page < 200; page++ {
		endpoint := fmt.Sprintf("https://games.roblox.com/v1/games/%d/game-passes?limit=100&sortOrder=Asc", universeID)
		if cursor != "" {
			endpoint += "&cursor=" + url.QueryEscape(cursor)
		}

		status, body, err := send(c, func() (*http.Request, error) {
			return http.NewRequest("GET", endpoint, http.NoBody)
		})
		if err != nil {
			return ids, err
		}
		if status != http.StatusOK {
			return ids, classify(status, body, strconv.Itoa(status))
		}

		var parsed struct {
			NextPageCursor string `json:"nextPageCursor"`
			Data           []struct {
				ID int64 `json:"id"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil {
			return ids, err
		}
		for _, entry := range parsed.Data {
			ids[entry.ID] = struct{}{}
		}
		if parsed.NextPageCursor == "" {
			break
		}
		cursor = parsed.NextPageCursor
	}
	return ids, nil
}
