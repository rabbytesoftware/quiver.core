package process

import "time"

func endsByItself(
	pid int,
	patience time.Duration,
) bool {
	told := make(chan bool, 1)
	go func() { told <- awaitEndByItself(pid) }()
	timer := time.NewTimer(patience)
	defer timer.Stop()
	select {
	case isByItself := <-told:
		return isByItself
	case <-timer.C:
		return false
	}
}
