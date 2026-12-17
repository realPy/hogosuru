// Package websocket exchanges messages with a server.
//
//	c, err := websocket.Dial("wss://example.com/chat")
//	if err != nil {
//		return err
//	}
//	defer c.Close()
//	err = c.Write("hello")
//	for {
//		m, err := c.Read()
//		if err != nil {
//			return err // io.EOF, or a *websocket.Closed
//		}
//		println(m.Text)
//	}
//
// Dial and Read wait: call them from a goroutine, not from a callback.
package websocket
