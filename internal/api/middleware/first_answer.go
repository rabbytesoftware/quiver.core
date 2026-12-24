package middleware

import (
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

func OnFirstAnswer(
	answered func(),
) gin.HandlerFunc {
	first := sync.Once{}
	return func(
		c *gin.Context,
	) {
		c.Next()
		if websocket.IsWebSocketUpgrade(c.Request) {
			return
		}
		first.Do(answered)
	}
}
