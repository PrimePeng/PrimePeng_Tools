package router

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gongju-admin/backend/config"
	"gongju-admin/backend/internal/model"
	"gongju-admin/backend/internal/pkg"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type testResponse struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func TestUserProfileRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	root := t.TempDir()
	config.C = config.Config{
		JWTSecret: "user-profile-test-secret",
		UploadDir: filepath.Join(root, "uploads"),
	}

	db, err := gorm.Open(sqlite.Open(filepath.Join(root, "test.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.User{}); err != nil {
		t.Fatal(err)
	}
	pkg.DB = db

	user := model.User{OpenID: "openid-1", Nickname: "旧昵称", Status: 1}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	token, err := pkg.GenUserToken(user.ID)
	if err != nil {
		t.Fatal(err)
	}
	engine := Setup(nil)

	t.Run("requires authentication", func(t *testing.T) {
		response := performJSONRequest(t, engine, http.MethodPut, "/api/user/me", `{"nickname":"新昵称"}`, "")
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("code = %d, want %d", response.Code, http.StatusUnauthorized)
		}
	})

	t.Run("updates own nickname", func(t *testing.T) {
		response := performJSONRequest(t, engine, http.MethodPut, "/api/user/me", `{"nickname":"  新昵称  "}`, token)
		if response.Code != 0 {
			t.Fatalf("code = %d, message = %s", response.Code, response.Message)
		}
		var got model.User
		if err := json.Unmarshal(response.Data, &got); err != nil {
			t.Fatal(err)
		}
		if got.ID != user.ID || got.Nickname != "新昵称" {
			t.Fatalf("user = %+v", got)
		}
		if err := db.First(&got, user.ID).Error; err != nil {
			t.Fatal(err)
		}
		if got.Nickname != "新昵称" {
			t.Fatalf("persisted nickname = %q", got.Nickname)
		}
	})

	t.Run("rejects empty nickname", func(t *testing.T) {
		response := performJSONRequest(t, engine, http.MethodPut, "/api/user/me", `{"nickname":"   "}`, token)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("code = %d, want %d", response.Code, http.StatusBadRequest)
		}
	})

	var firstAvatar string
	t.Run("uploads png and serves it publicly", func(t *testing.T) {
		png := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 32)...)
		response := performUploadRequest(t, engine, token, "avatar.png", png)
		if response.Code != 0 {
			t.Fatalf("code = %d, message = %s", response.Code, response.Message)
		}
		var got model.User
		if err := json.Unmarshal(response.Data, &got); err != nil {
			t.Fatal(err)
		}
		firstAvatar = got.Avatar
		if !strings.HasPrefix(firstAvatar, "/uploads/avatars/") || filepath.Ext(firstAvatar) != ".png" {
			t.Fatalf("avatar = %q", firstAvatar)
		}
		if _, err := os.Stat(filepath.Join(config.C.UploadDir, "avatars", filepath.Base(firstAvatar))); err != nil {
			t.Fatal(err)
		}

		req := httptest.NewRequest(http.MethodGet, firstAvatar, nil)
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, req)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d", recorder.Code)
		}
		if !bytes.Equal(recorder.Body.Bytes(), png) {
			t.Fatal("public avatar content differs from upload")
		}
	})

	t.Run("accepts jpeg and removes previous local avatar", func(t *testing.T) {
		jpeg := append([]byte("\xff\xd8\xff\xe0"), bytes.Repeat([]byte{0}, 32)...)
		response := performUploadRequest(t, engine, token, "avatar.jpg", jpeg)
		if response.Code != 0 {
			t.Fatalf("code = %d, message = %s", response.Code, response.Message)
		}
		var got model.User
		if err := json.Unmarshal(response.Data, &got); err != nil {
			t.Fatal(err)
		}
		if filepath.Ext(got.Avatar) != ".jpg" {
			t.Fatalf("avatar = %q", got.Avatar)
		}
		if _, err := os.Stat(filepath.Join(config.C.UploadDir, "avatars", filepath.Base(firstAvatar))); !os.IsNotExist(err) {
			t.Fatalf("previous avatar still exists: %v", err)
		}
	})

	t.Run("rejects disguised file type", func(t *testing.T) {
		response := performUploadRequest(t, engine, token, "avatar.png", []byte("not an image"))
		if response.Code != http.StatusBadRequest {
			t.Fatalf("code = %d, want %d", response.Code, http.StatusBadRequest)
		}
	})

	t.Run("rejects file over two megabytes", func(t *testing.T) {
		data := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 2*1024*1024)...)
		response := performUploadRequest(t, engine, token, "avatar.png", data)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("code = %d, want %d", response.Code, http.StatusBadRequest)
		}
	})
}

func performJSONRequest(t *testing.T, engine http.Handler, method, target, body, token string) testResponse {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return performRequest(t, engine, req)
}

func performUploadRequest(t *testing.T, engine http.Handler, token, filename string, data []byte) testResponse {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("avatar", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(part, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/user/avatar", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	return performRequest(t, engine, req)
}

func performRequest(t *testing.T, engine http.Handler, req *http.Request) testResponse {
	t.Helper()
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, req)
	var response testResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v; body = %s", err, recorder.Body.String())
	}
	return response
}
