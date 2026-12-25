package main

import (
	"strconv"

	"golang.org/x/sys/unix"
)

func processJob(pid int) jobInfo {
	p, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || int(p.Proc.P_pid) != pid || p.Eproc.Tpgid <= 0 {
		return jobInfo{}
	}
	var name []byte
	for _, c := range p.Proc.P_comm {
		if c == 0 {
			break
		}
		name = append(name, byte(c))
	}
	return jobInfo{
		parent: int(p.Eproc.Ppid), group: int(p.Eproc.Pgid), foreground: int(p.Eproc.Tpgid),
		tty: strconv.Itoa(int(p.Eproc.Tdev)), name: string(name),
		birth: strconv.FormatInt(p.Proc.P_starttime.Nano(), 10),
	}
}
