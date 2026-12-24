## 16:12Z
One point more, from golangci-lint on ef042e40: internal/api/v0/starting/starting.go:113, the switch over http.ConnState misses http.StateActive and http.StateIdle (exhaustive). Name them, or replace the switch by a question with a name.
The downloads part merges your result next: push as soon as it is green, and say FINISHED.
