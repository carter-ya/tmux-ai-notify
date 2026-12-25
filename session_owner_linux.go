package main

import (
	"os"
	"strconv"
	"strings"
)

// /proc/PID/stat fields 4, 5, 7, 8 and 22 identify the parent, process
// group, controlling terminal, foreground group and start time in ticks.
func processJob(pid int) jobInfo {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return jobInfo{}
	}
	_, tail, _ := strings.Cut(string(data), "(")
	end := strings.LastIndexByte(tail, ')')
	if end < 0 {
		return jobInfo{}
	}
	fields := strings.Fields(tail[end+1:])
	if len(fields) < 20 || fields[4] == "0" {
		return jobInfo{}
	}
	parent, _ := strconv.Atoi(fields[1])
	group, _ := strconv.Atoi(fields[2])
	foreground, _ := strconv.Atoi(fields[5])
	return jobInfo{
		parent: parent, group: group, foreground: foreground,
		tty: fields[4], name: tail[:end], birth: fields[19],
	}
}
