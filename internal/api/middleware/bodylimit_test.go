package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestLimitBody(t *testing.T) {
	router := gin.New()
	router.Use(LimitBody(4, "/upload"))
	read := func(c *gin.Context) {
		if _, err := io.ReadAll(c.Request.Body); err != nil {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}
		c.Status(http.StatusOK)
	}
	router.POST("/json", read)
	router.POST("/upload", read)
	for _, tt := range []struct {
		path, body string
		want       int
	}{
		{"/json", "1234", http.StatusOK},
		{"/json", "12345", http.StatusRequestEntityTooLarge},
		{"/upload", "12345", http.StatusOK},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader(tt.body)))
		assert.Equal(t, tt.want, w.Code, tt)
	}
}
