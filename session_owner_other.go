//go:build !linux && !darwin

package main

func processJob(int) jobInfo { return jobInfo{} }
