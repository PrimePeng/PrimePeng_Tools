package model

import "time"

// Setting is a global key/value configuration entry (e.g. mini-program AppID/AppSecret).
// `Key` is unique; values are stored as text so both short strings and secrets fit.
type Setting struct {
	ID        uint      `json:"id" gorm:"primaryKey"`
	Key       string    `json:"key" gorm:"size:64;uniqueIndex"`
	Value     string    `json:"value" gorm:"type:text"`
	UpdatedAt time.Time `json:"updatedAt"`
}
