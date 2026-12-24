package middleware

import (
	"sync"

	"github.com/gin-gonic/gin"
)

func OnFirstAnswer(
	answered func(),
) gin.HandlerFunc {
	first := sync.Once{}
	return func(
		c *gin.Context,
	) {
		c.Next()
		first.Do(answered)
	}
}
