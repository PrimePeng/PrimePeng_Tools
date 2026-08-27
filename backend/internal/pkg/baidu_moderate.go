package pkg

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// 百度内容审核（图像）接入点。
// 文档：https://cloud.baidu.com/doc/ANTIPORN/s/jk42xep4e
const (
	baiduTokenURL     = "https://aip.baidubce.com/oauth/2.0/token"
	baiduImgCensorURL = "https://aip.baidubce.com/rest/2.0/solution/v1/img_censor/v2/user_defined"
)

// baiduTokenCache 缓存 access_token，避免每次审核都申请。
// 百度 token 有效期通常为 30 天；这里提前 5 分钟过期以留缓冲。
type baiduTokenCache struct {
	token   string
	expires time.Time
}

var (
	baiduTokenMu sync.Mutex
	baiduTokens  = map[string]*baiduTokenCache{} // 以 apiKey 为键
)

// GetBaiduAccessToken 获取（并缓存）百度 access_token。
// 使用 client_credentials 模式：用 API Key + Secret Key 换取。
func GetBaiduAccessToken(apiKey, secretKey string) (string, error) {
	baiduTokenMu.Lock()
	if c, ok := baiduTokens[apiKey]; ok && time.Now().Before(c.expires) {
		t := c.token
		baiduTokenMu.Unlock()
		return t, nil
	}
	baiduTokenMu.Unlock()

	q := url.Values{}
	q.Set("grant_type", "client_credentials")
	q.Set("client_id", apiKey)
	q.Set("client_secret", secretKey)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(baiduTokenURL + "?" + q.Encode())
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var tr struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		Error       string `json:"error"`
		ErrorDesc   string `json:"error_description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return "", err
	}
	if tr.AccessToken == "" {
		return "", fmt.Errorf("获取百度 token 失败: %s %s", tr.Error, tr.ErrorDesc)
	}

	expires := time.Now().Add(time.Duration(tr.ExpiresIn)*time.Second - 5*time.Minute)
	baiduTokenMu.Lock()
	baiduTokens[apiKey] = &baiduTokenCache{token: tr.AccessToken, expires: expires}
	baiduTokenMu.Unlock()
	return tr.AccessToken, nil
}

// BaiduModerationHit 是单条命中项（如色情/暴恐/广告等）。
type BaiduModerationHit struct {
	Type        string  `json:"type"`        // 1 色情 2 性感 3 暴恐 4 恶心 5 水印码 6 政治 7 广告 8 自定义…
	Msg         string  `json:"msg"`         // 命中类型文案，如「色情」
	Probability float64 `json:"probability"` // 置信度
	DatasetName string  `json:"datasetName"`
}

// BaiduModerationResult 是归一化后的审核结果。
type BaiduModerationResult struct {
	Conclusion     string               `json:"conclusion"`     // 合规 / 不合规 / 疑似 / 审核失败
	ConclusionType int                  `json:"conclusionType"` // 1 合规 2 不合规 3 疑似 4 审核失败
	Hits           []BaiduModerationHit `json:"hits"`
}

// BaiduImgCensor 调用百度图像审核接口（user_defined）。
// imageB64 为不含 data-uri 前缀的 base64 字符串；imgURL 为图片地址，二者二选一。
func BaiduImgCensor(accessToken, imageB64, imgURL string) (*BaiduModerationResult, error) {
	if accessToken == "" {
		return nil, fmt.Errorf("access_token 为空")
	}
	form := url.Values{}
	switch {
	case imageB64 != "":
		form.Set("image", imageB64)
	case imgURL != "":
		form.Set("imgUrl", imgURL)
	default:
		return nil, fmt.Errorf("image 与 imgUrl 至少提供一个")
	}
	// token 已是 URL 安全字符，直接拼接即可（不要二次 encode）。
	u := baiduImgCensorURL + "?access_token=" + accessToken
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Post(u, "application/x-www-form-urlencoded", bytes.NewBufferString(form.Encode()))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var br struct {
		Conclusion    string `json:"conclusion"`
		ConclusionType int    `json:"conclusionType"`
		Data          []struct {
			Type        string  `json:"type"`
			Msg         string  `json:"msg"`
			Probability float64 `json:"probability"`
			DatasetName string  `json:"datasetName"`
		} `json:"data"`
		ErrorCode int    `json:"error_code"`
		ErrorMsg  string `json:"error_msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&br); err != nil {
		return nil, err
	}
	if br.ErrorCode != 0 {
		return nil, fmt.Errorf("百度审核错误 %d: %s", br.ErrorCode, br.ErrorMsg)
	}

	res := &BaiduModerationResult{
		Conclusion:     br.Conclusion,
		ConclusionType: br.ConclusionType,
	}
	for _, d := range br.Data {
		res.Hits = append(res.Hits, BaiduModerationHit{
			Type:        d.Type,
			Msg:         d.Msg,
			Probability: d.Probability,
			DatasetName: d.DatasetName,
		})
	}
	return res, nil
}
