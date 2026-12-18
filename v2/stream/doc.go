// Package stream converts the streams of the browser to io.Reader and io.Writer,
// and back.
//
//	resp, err := fetch.Do("big.csv.gz", fetch.Request{})
//	body, err := stream.Body(resp.Ref)
//	text, err := stream.Decompress(body, dom.CompressionFormatGzip)
//	r := stream.NewReader(text)
//	defer r.Close()
//	scanner := bufio.NewScanner(r)
//
// Reading and writing wait: call them from a goroutine, not from a callback.
package stream
