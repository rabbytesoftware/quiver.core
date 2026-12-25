package process

import (
	"slices"
	"time"
)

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

func (p *baseProcess) collectFirst() {
	isStillThere := slices.Contains(p.left, p.started.ProcessID)
	if isStillThere {
		p.awaitKill()
		go p.reap()
		return
	}
	p.collect()
	p.noteExit(p.cmd.ProcessState.ExitCode())
}

func (p *baseProcess) leaveFirst(
	told <-chan struct{},
) {
	p.awaitKill()
	left := p.stillThere()
	if !p.isToldOver() {
		p.left = left
		go p.reapAfter(told)
		return
	}
	p.left = p.stillThere()
	p.reap()
	p.noteExit(p.cmd.ProcessState.ExitCode())
}

func (p *baseProcess) reapAfter(
	told <-chan struct{},
) {
	<-told
	p.reap()
}
