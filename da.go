package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"
)

type Donation struct {
	ID             int64
	Amount         json.Number
	Currency, Name string
}

func donations(token string, last int64, ready bool) ([]Donation, error) {
	client := http.Client{Timeout: 10 * time.Second}
	var items []Donation
	for page := 1; ; page++ {
		if page > 1 {
			time.Sleep(time.Second)
		}
		req, err := http.NewRequest("GET", fmt.Sprintf("https://www.donationalerts.com/api/v1/alerts/donations?page=%d", page), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if res.StatusCode != 200 {
			res.Body.Close()
			return nil, fmt.Errorf("HTTP %d", res.StatusCode)
		}
		var batch struct {
			Data []Donation
			Meta struct {
				Last int `json:"last_page"`
			}
		}
		err = json.NewDecoder(res.Body).Decode(&batch)
		res.Body.Close()
		if err != nil {
			return nil, err
		}
		if batch.Data == nil {
			return nil, fmt.Errorf("нет списка донатов")
		}
		stop := !ready || page >= batch.Meta.Last
		for _, d := range batch.Data {
			if d.ID <= last {
				stop = true
			} else {
				items = append(items, d)
			}
		}
		if stop {
			break
		}
	}
	slices.SortFunc(items, func(a, b Donation) int { return cmp.Compare(a.ID, b.ID) })
	return items, nil
}

func (g *Goal) apply(items []Donation) error {
	now := time.Now().UnixMilli()
	for _, d := range items {
		if d.ID <= g.LastID {
			continue
		}
		if g.Ready && d.Currency == "RUB" && d.Name == "donation" {
			if err := g.add(cents(d.Amount.String()), now); err != nil {
				return fmt.Errorf("донат %d: %w", d.ID, err)
			}
		}
		g.LastID = d.ID
	}
	g.Ready = true
	return nil
}
