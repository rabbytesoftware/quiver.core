package ws

import (
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
)

func Stream(
	c *gin.Context,
	leave func(),
	write func(send func(data []byte) bool) bool,
) {
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}

	cl := newClient()
	var pumps sync.WaitGroup
	pumps.Go(func() {
		writePump(conn, cl)
	})
	pumps.Go(func() {
		defer leave()
		readPump(conn)
	})

	defer pumps.Wait()

	if write(cl.queue) {
		cl.requestFinish()
		return
	}
	close(cl.done)
}
